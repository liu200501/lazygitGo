package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Fork is a copy of the project in the viewer's own account.
type Fork struct {
	// Owner and Name are its path: the account, and what the copy is called.
	Owner, Name string
	// SSH and HTTP are the addresses Git takes it from.
	SSH, HTTP string
}

// forker is an adapter that can make a fork. The rest leave it to their page.
type forker interface {
	// fork answers the viewer's copy, and makes it where there is none yet.
	fork(context.Context) (Fork, error)
}

// Some servers fill a copy after they have answered. forkWait is how long that
// may take, and forkPause the time between two looks.
var forkWait, forkPause = 2 * time.Minute, time.Second

// Fork answers the viewer's copy of the project, made now if there was none.
func (c *cliClient) Fork(ctx context.Context) (Fork, error) {
	a, tool, err := c.adapter(ctx)
	if err != nil {
		return Fork{}, err
	}
	maker, ok := a.(forker)
	if !ok {
		return Fork{}, errNoWrite
	}
	fork, err := maker.fork(ctx)
	return fork, c.explainWrite(ctx, toolProvider(tool), err)
}

func newFork(path, ssh, http string) Fork {
	at := strings.LastIndex(path, "/")
	return Fork{Owner: path[:max(at, 0)], Name: path[at+1:], SSH: ssh, HTTP: http}
}

func waitForFork(ctx context.Context, filled func() bool) error {
	for deadline := time.Now().Add(forkWait); !filled(); {
		if time.Now().After(deadline) {
			return Notice("The server is still copying the project. Try again in a moment.")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(forkPause):
		}
	}
	return nil
}

func (a githubAdapter) fork(ctx context.Context) (Fork, error) {
	var made struct {
		Path string `json:"full_name"`
		SSH  string `json:"ssh_url"`
		HTTP string `json:"clone_url"`
	}
	// It answers with the fork there is, if there is one.
	if err := a.c.run(ctx, "gh", writeAPIFields(http.MethodPost, "repos/{owner}/{repo}/forks", nil), &made); err != nil {
		return Fork{}, err
	}
	return newFork(made.Path, made.SSH, made.HTTP), waitForFork(ctx, func() bool {
		var branches []struct {
			Name string `json:"name"`
		}
		return a.get(ctx, "repos/"+made.Path+"/branches?per_page=1", &branches) == nil && len(branches) > 0
	})
}

func (a gitlabAdapter) fork(ctx context.Context) (Fork, error) {
	type project struct {
		ID      int64  `json:"id"`
		Path    string `json:"path_with_namespace"`
		SSH     string `json:"ssh_url_to_repo"`
		HTTP    string `json:"http_url_to_repo"`
		Import  string `json:"import_status"`
		Problem string `json:"import_error"`
	}
	var own []project
	if err := a.get(ctx, gitlabProject+"/forks?owned=true&per_page=1", &own); err != nil {
		return Fork{}, err
	}
	var made project
	if len(own) > 0 {
		made = own[0]
	} else if err := a.c.run(ctx, "glab", writeAPIFields(http.MethodPost, gitlabProject+"/fork", nil), &made); err != nil {
		return Fork{}, err
	}
	copying := func() bool { return made.Import == "scheduled" || made.Import == "started" }
	err := waitForFork(ctx, func() bool {
		var now project
		if copying() && a.get(ctx, "projects/"+strconv.FormatInt(made.ID, 10), &now) == nil && now.ID == made.ID {
			made = now
		}
		return !copying()
	})
	if err == nil && made.Import == "failed" {
		err = fmt.Errorf("the project was not copied: %s", made.Problem)
	}
	return newFork(made.Path, made.SSH, made.HTTP), err
}

func (a giteaAdapter) fork(ctx context.Context) (Fork, error) {
	type repository struct {
		Path  string    `json:"full_name"`
		SSH   string    `json:"ssh_url"`
		HTTP  string    `json:"clone_url"`
		Owner giteaUser `json:"owner"`
	}
	var made repository
	err := a.send(ctx, http.MethodPost, "{repository}/forks", map[string]any{}, &made)
	if err != nil {
		// It refuses a second one. The first is among those of the project.
		var viewer giteaUser
		if a.get(ctx, "user", &viewer) != nil || viewer.Login == "" {
			return Fork{}, err
		}
		for page := 1; page <= 20; page++ {
			var forks []repository
			if a.get(ctx, "{repository}/forks?limit=50&page="+strconv.Itoa(page), &forks) != nil || len(forks) == 0 {
				return Fork{}, err
			}
			for _, fork := range forks {
				if strings.EqualFold(fork.Owner.Login, viewer.Login) {
					return newFork(fork.Path, fork.SSH, fork.HTTP), nil
				}
			}
		}
		return Fork{}, err
	}
	return newFork(made.Path, made.SSH, made.HTTP), nil
}

func (a bitbucketServerAdapter) fork(ctx context.Context) (Fork, error) {
	answer := func(r bitbucketServerRepository) Fork {
		fork := Fork{Owner: r.Project.Key, Name: r.Slug}
		for _, link := range r.Links.Clone {
			if link.Name == "ssh" {
				fork.SSH = link.Href
			} else {
				fork.HTTP = link.Href
			}
		}
		return fork
	}
	var made bitbucketServerRepository
	err := a.send(ctx, http.MethodPost, "{repository}", map[string]any{}, &made)
	if err == nil {
		return answer(made), nil
	}
	// It refuses a second one of the same name in the viewer's own project.
	viewer, unknown := a.account(ctx)
	var forks struct {
		Values []bitbucketServerRepository `json:"values"`
	}
	if unknown != nil || a.get(ctx, "{repository}/forks?limit=100", &forks) != nil {
		return Fork{}, err
	}
	for _, fork := range forks.Values {
		if owner, personal := strings.CutPrefix(fork.Project.Key, "~"); personal && (strings.EqualFold(owner, viewer.Slug) || strings.EqualFold(owner, viewer.Name)) {
			return answer(fork), nil
		}
	}
	return Fork{}, err
}

// ForkAddress is where Git finds the fork when it reaches the project it was
// made of at base: by the same way, and by the same name of the server, which
// may be an alias of the SSH configuration or one only this network knows.
func ForkAddress(base string, fork Fork) (string, error) {
	path := func(address string) string {
		if _, rest, ok := strings.Cut(address, "://"); ok {
			_, path, _ := strings.Cut(rest, "/")
			return path
		}
		_, path, _ := strings.Cut(address, ":")
		return strings.TrimPrefix(path, "/")
	}
	address := ""
	scheme, _, spelled := strings.Cut(base, "://")
	at, err := url.Parse(base)
	host, _, short := strings.Cut(base, ":")
	switch {
	case spelled && err == nil && at.Host != "" && (scheme == "http" || scheme == "https"):
		if rest := path(fork.HTTP); rest != "" {
			address = (&url.URL{Scheme: at.Scheme, User: at.User, Host: at.Host}).String() + "/" + rest
		}
	case spelled && err == nil && at.Host != "" && strings.HasSuffix(scheme, "ssh"):
		if rest := path(fork.SSH); rest != "" {
			address = (&url.URL{Scheme: at.Scheme, User: at.User, Host: at.Host}).String() + "/" + rest
		}
	case !spelled && short && !strings.ContainsAny(host, `/\`):
		if rest := path(fork.SSH); rest != "" {
			address = host + ":" + rest
		}
	}
	for _, other := range []string{fork.HTTP, fork.SSH} {
		if address == "" {
			address = other
		}
	}
	if address == "" {
		return "", errors.New("the server did not say where the fork is")
	}
	return address, nil
}
