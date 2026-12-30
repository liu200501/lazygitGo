package repository

import (
	"testing"
	"time"
)

func TestHostingRefusalReadsTheServersReasons(t *testing.T) {
	for output, want := range map[string]string{
		`{"message":"Validation Failed","errors":[{"resource":"PullRequest","code":"custom","message":"A pull request already exists for a:b."}],"status":"422"}gh: Validation Failed (HTTP 422)`: "A pull request already exists for a:b. (HTTP 422)",
		`{"message":"Validation Failed","errors":[{"resource":"PullRequest","field":"base","code":"invalid"}]}gh: Validation Failed (HTTP 422)`:                                                   "base is invalid (HTTP 422)",
		`{"message":"Not Found","status":"404"}gh: Not Found (HTTP 404)`:                                                             "Not Found (HTTP 404)",
		`{"message":["Another open merge request already exists for this source branch: !20"]}glab: map[message:[Another]]`:          "Another open merge request already exists for this source branch: !20",
		`{"message":{"target_branch":["does not exist"]}}glab: map[]`:                                                                "target branch does not exist",
		`{"error":"insufficient_scope","error_description":"The request requires higher privileges."}glab: 403 Forbidden (HTTP 403)`: "insufficient_scope; The request requires higher privileges. (HTTP 403)",
		"error connecting to api.github.com": "",
		`{"unfinished`:                       "",
		`{"data":{}}`:                        "",
	} {
		if got := hostingRefusal(output); got != want {
			t.Errorf("%s\n got %q\nwant %q", output, got, want)
		}
	}
}

func TestHostingRetryAfterReadsTheRateLimit(t *testing.T) {
	for output, want := range map[string]time.Duration{
		"Rate limit exceeded\nglab: HTTP 429\nglab: rate limited by burst, retry after 18s": 19 * time.Second,
		"glab: HTTP 429\nretry after 3600s":                                                 0,
		"glab: HTTP 500\nretry after 5s":                                                    0,
		"glab: HTTP 429 without an indication":                                              0,
	} {
		if got := hostingRetryAfter(output); got != want {
			t.Errorf("%q = %v, want %v", output, got, want)
		}
	}
}
