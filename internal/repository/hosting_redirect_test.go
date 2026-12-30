package repository

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// A 301 turns a POST into a GET, whose answer must not pass for the write.
func TestRedirectedWriteIsAnError(t *testing.T) {
	clients := map[string]func(root string, args ...string) (string, error){
		"gitea": func(root string, args ...string) (string, error) {
			return runGitea(context.Background(), giteaTarget{root: root, owner: "o", name: "r"}, append([]string{"api"}, args...))
		},
		"gerrit": func(root string, args ...string) (string, error) {
			return runGerrit(context.Background(), gerritTarget{root: root, project: "p"}, append([]string{"api"}, args...))
		},
	}
	for name, run := range clients {
		t.Run(name, func(t *testing.T) {
			var seen []string
			status := http.StatusMovedPermanently
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if path, ok := strings.CutPrefix(r.URL.Path, "/moved"); ok {
					seen = append(seen, r.Method)
					_, _ = w.Write([]byte(`{"path":"` + path + `"}`))
					return
				}
				http.Redirect(w, r, "/moved"+r.URL.Path, status)
			}))
			defer server.Close()
			write := []string{"--method", "POST", "things/1", "--body", `{"body":"hi"}`}

			_, err := run(server.URL, write...)
			if err == nil || !strings.Contains(err.Error(), "nothing was changed") || !strings.Contains(err.Error(), server.URL) {
				t.Errorf("redirected write: err = %v", err)
			}
			if len(seen) != 0 {
				t.Errorf("the write was followed as %v", seen)
			}
			if _, err := run(server.URL, "things/1"); err != nil {
				t.Errorf("redirected read: %v", err)
			}
			status = http.StatusTemporaryRedirect
			if _, err := run(server.URL, write...); err != nil {
				t.Errorf("a 307 keeps the method: %v", err)
			}
			if !slices.Equal(seen, []string{"GET", "POST"}) {
				t.Errorf("followed as %v", seen)
			}
		})
	}
}
