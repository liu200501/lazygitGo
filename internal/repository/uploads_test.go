package repository

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestUploadsToGitHubAndGitLab(t *testing.T) {
	ctx := context.Background()
	for _, test := range []struct {
		remote, name string
		kinds        UploadKinds
		answers      map[string]string // by a part of the call
		want         HostedFile
		refusal      UploadRefusal
	}{
		{"git@github.com:team/app.git", "a.png", UploadsMedia, map[string]string{"repos/{owner}/{repo}": `{"id":5,"html_url":"https://github.com/team/app"}`,
			"https://uploads.github.com/user-attachments/assets?content_type=image%2Fpng&name=a.png&repository_id=5": `{"url":"https://github.com/user-attachments/assets/x"}`},
			HostedFile{Address: "https://github.com/user-attachments/assets/x"}, ""},
		{"git@github.com:team/app.git", "a.mp4", UploadsMedia, map[string]string{"repos/{owner}/{repo}": `{"id":5,"html_url":"https://tenant.ghe.com/team/app"}`,
			"https://uploads.tenant.ghe.com/": `{"url":"https://h/x"}`}, HostedFile{Address: "https://h/x", Playing: "https://h/x"}, ""},
		{"git@github.com:team/app.git", "a.png", UploadsMedia, map[string]string{"repos/{owner}/{repo}": `{"id":5,"html_url":"https://github.com/team/app"}`,
			"https://uploads.": "!gh: Not Found (HTTP 404)"}, HostedFile{}, UploadNeedsWrite},
		{"git@github.com:team/app.git", "a.png", UploadsMedia, map[string]string{"repos/{owner}/{repo}": `{"id":5,"html_url":"https://git.example.com/team/app"}`}, HostedFile{}, UploadEnterprise},
		{"git@github.com:team/app.git", "a.pdf", UploadsMedia, nil, HostedFile{}, UploadMediaOnly},
		{"https://gitlab.com/team/app.git", "a.pdf", UploadsFiles, map[string]string{"/a.pdf": `{"url":"/uploads/1/a.pdf"}`}, HostedFile{Address: "/uploads/1/a.pdf"}, ""},
		{"https://gitlab.com/team/app.git", "a.mov", UploadsFiles, map[string]string{"file=@": `{"url":"/uploads/1/a.mov"}`}, HostedFile{Address: "/uploads/1/a.mov", Playing: "![a](/uploads/1/a.mov)"}, ""},
		{"https://gitlab.com/team/app.git", "a.pdf", UploadsFiles, map[string]string{"file=@": "!413 Request Entity Too Large"}, HostedFile{}, UploadTooLarge},
	} {
		_, session, _ := newHostingSession(t, test.remote)
		s := session.(*gitSession)
		runLocalHostingCommand = func(_ context.Context, _, _ string, arguments []string) (string, error) {
			call, best, answer := strings.Join(arguments, " "), 0, "!unexpected: "+strings.Join(arguments, " ")
			for part, text := range test.answers {
				if strings.Contains(call, part) && len(part) > best {
					best, answer = len(part), text
				}
			}
			if text, refused := strings.CutPrefix(answer, "!"); refused {
				return "", errors.New(text)
			}
			return answer, nil
		}
		if got := s.HostingUploads(ctx); got != test.kinds {
			t.Errorf("%s takes %v", test.remote, got)
		}
		got, err := s.HostingUpload(ctx, "/somewhere/"+test.name, []byte("data"))
		if test.refusal != "" && !errors.Is(err, test.refusal) || test.refusal == "" && err != nil || got != test.want {
			t.Errorf("%s to %s: %+v, %v", test.name, test.remote, got, err)
		}
	}
}

func TestUploadsToTheAppsOwnServers(t *testing.T) {
	ctx, asked := context.Background(), []string{}
	rules := `{"enabled":true,"allowed_types":".png, .TXT","max_size":1}`
	refuse := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			for _, field := range []string{"file", "attachment"} {
				if file, header, err := r.FormFile(field); err == nil {
					data, _ := io.ReadAll(file)
					asked = append(asked, field+" "+header.Filename+" "+string(data))
				}
			}
			if refuse != "" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, refuse)
				return
			}
		}
		switch path := r.URL.Path; {
		case strings.HasSuffix(path, "settings/attachment"):
			_, _ = io.WriteString(w, rules)
		case strings.HasSuffix(path, "/attachments"):
			_, _ = io.WriteString(w, `{"attachments":[{"id":"9"}]}`)
		case strings.HasSuffix(path, "/assets"):
			_, _ = io.WriteString(w, `{"uuid":"u-1"}`)
		default:
			_, _ = io.WriteString(w, `{"id":4}`)
		}
	}))
	t.Cleanup(server.Close)
	_, session, _ := newHostingSession(t, "https://git.example.com/team/app.git")
	s := session.(*gitSession)

	s.SetHostingEnvironment(PullRequestBitbucket, []string{"BITBUCKET_URL=" + server.URL})
	if err := s.HostingAccepts(ctx, "a.png", 3); !errors.Is(err, UploadNoToken) {
		t.Errorf("without a token: %v", err)
	}
	s.SetHostingEnvironment(PullRequestBitbucket, []string{"BITBUCKET_URL=" + server.URL, "BITBUCKET_TOKEN=tok"})
	if got, err := s.HostingUpload(ctx, "a \"b\".txt", []byte("text")); err != nil || got.Address != "attachment:4/9" || asked[0] != "file a _b_.txt text" {
		t.Errorf("to Bitbucket: %+v, %v, asked %q", got, err, asked)
	}

	s.SetHostingEnvironment(PullRequestGitea, []string{"GITEA_URL=" + server.URL, "GITEA_TOKEN=tok"})
	for _, test := range []struct {
		name string
		size int64
		want error
	}{
		{"a.png", 3, nil}, {"a.txt", 3, nil}, {"a.exe", 3, UploadType}, {"a.png", 2 << 20, UploadTooLarge}, {"a.png", 0, UploadEmpty}, {"a.png", UploadLimit + 1, UploadOver50MB},
	} {
		if err := s.HostingAccepts(ctx, test.name, test.size); !errors.Is(err, test.want) {
			t.Errorf("%s of %d bytes: %v, want %v", test.name, test.size, err, test.want)
		}
	}
	rules = `{"enabled":false}`
	if err := s.HostingAccepts(ctx, "a.png", 3); !errors.Is(err, UploadOff) {
		t.Errorf("turned off: %v", err)
	}
	if id, err := s.HostingAttach(ctx, "{repository}/issues/1/assets", "截图.png", []byte("png")); err != nil || id != "u-1" || asked[1] != "attachment 截图.png png" {
		t.Errorf("to Gitea: %q, %v, asked %q", id, err, asked)
	}
	refuse = `{"message":"This file cannot be uploaded or modified due to a forbidden file extension or type."}`
	if _, err := s.HostingAttach(ctx, "{repository}/issues/1/assets", "a.png", []byte("png")); !errors.Is(err, UploadType) {
		t.Errorf("a refused type: %v", err)
	}
	if !s.HostingAttaches(ctx) {
		t.Error("Gitea's files do not go onto what was posted")
	}

	s.SetHostingEnvironment(PullRequestBitbucket, []string{"BITBUCKET_URL=https://bitbucket.org", "BITBUCKET_TOKEN=tok"})
	if err := s.HostingAccepts(ctx, "a.png", 3); !errors.Is(err, UploadBitbucketCloud) || s.HostingUploads(ctx) != UploadsNothing {
		t.Errorf("to Bitbucket Cloud: %v", err)
	}
}

func TestRequestBranchIsPushedWhereItGoes(t *testing.T) {
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	bare := map[string]string{}
	for _, name := range []string{"origin", "fork"} {
		bare[name] = filepath.Join(t.TempDir(), name+".git")
		runGit(t, dir, "init", "--bare", "--initial-branch=main", bare[name])
		runGit(t, dir, "remote", "add", name, bare[name])
	}
	runGit(t, dir, "push", "origin", "HEAD:refs/heads/main")
	runGit(t, dir, "fetch", "origin")
	runGit(t, dir, "checkout", "-b", "work", "--track", "origin/main")
	writeHistoryCommit(t, dir, "a.txt", "one\n", "Add")
	head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	before := gitOutput(t, bare["origin"], "rev-parse", "main")
	source := session.(RequestSourceSession)
	for _, remote := range []string{"", "fork"} {
		if err := source.PushRequestBranch(ctx, "work", remote); err != nil {
			t.Fatal(err)
		}
		if remote == "" {
			remote = "origin"
		}
		if got := strings.TrimSpace(gitOutput(t, bare[remote], "rev-parse", "work")); got != head {
			t.Errorf("%s has %s, want %s", remote, got, head)
		}
	}
	// The branch follows main, which must not get its commits.
	if after := gitOutput(t, bare["origin"], "rev-parse", "main"); after != before {
		t.Error("the target was pushed to")
	}
	if source.PushRequestBranch(ctx, "gone", "") == nil {
		t.Error("a branch that is not there was pushed")
	}
}
