package repository

import (
	"errors"
	"fmt"
	"net/http"
)

// doHostingRequest sends one request to a hosting server. A 301, 302 or 303
// makes Go's client repeat a write as a GET without its body, and the page
// that GET reads would pass for the write having worked, so a write is never
// followed that way. Reads, and the 307 and 308 that keep the method, are.
func doHostingRequest(client *http.Client, request *http.Request) (*http.Response, error) {
	follow := *hostingClient(request.Context(), client)
	if request.ContentLength > 1<<20 {
		// A file on a slow line takes longer than an answer may: its caller's
		// context ends it.
		follow.Timeout = 0
	}
	follow.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if next.Method != via[0].Method {
			return http.ErrUseLastResponse
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	response, err := follow.Do(request)
	if err != nil || response.StatusCode < 300 || response.StatusCode >= 400 || request.Method == http.MethodGet {
		return response, err
	}
	defer response.Body.Close()
	where := "another address"
	if location, err := response.Location(); err == nil && location.Host != "" {
		where = location.Scheme + "://" + location.Host
	}
	return nil, fmt.Errorf("nothing was changed: the server redirects to %s (HTTP %d). Set that server address in Git setup", where, response.StatusCode)
}
