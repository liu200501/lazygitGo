package app

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// The rules that read what an agent is doing off its screen go out of date with
// each new look of an agent. A running app takes later ones from its repository,
// without waiting for a release of its own.

// agentRulesAddress is a seam for tests.
var agentRulesAddress = "https://raw.githubusercontent.com/FleetingEcho/lazygitGo/main/internal/agents/herdr/rules.json"

const (
	agentRulesEvery = 24 * time.Hour
	agentRulesWait  = 30 * time.Second
	agentRulesFile  = "agent-rules.json"
	// agentRulesTag has what the server calls the version that is kept.
	agentRulesTag = "agent-rules.etag"
)

// followAgentRules takes the rules kept from before, and looks for later ones now
// and once a day until stop is closed.
func followAgentRules(dir string, stop <-chan struct{}) {
	if dir == "" {
		return
	}
	safego.Go(func() {
		file := filepath.Join(dir, agentRulesFile)
		if data, err := os.ReadFile(file); err == nil {
			if _, err := agents.TakeRules(data); err != nil {
				_ = os.Remove(file)
			}
		}
		for {
			if info, err := os.Stat(file); err != nil || time.Since(info.ModTime()) >= agentRulesEvery {
				if err := updateAgentRules(dir); err != nil {
					log.Printf("rules for coding agents: %v", err)
				}
			}
			timer := time.NewTimer(nextUpdateCheck(agentRulesEvery))
			select {
			case <-stop:
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	})
}

// updateAgentRules keeps and takes the rules of the repository.
func updateAgentRules(dir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), agentRulesWait)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, agentRulesAddress, nil)
	if err != nil {
		return err
	}
	file, tag := filepath.Join(dir, agentRulesFile), filepath.Join(dir, agentRulesTag)
	request.Header.Set("User-Agent", "lazygitGo")
	if _, err := os.Stat(file); err == nil {
		if known, err := os.ReadFile(tag); err == nil {
			request.Header.Set("If-None-Match", strings.TrimSpace(string(known)))
		}
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusNotModified:
		now := time.Now()
		return os.Chtimes(file, now, now)
	case http.StatusOK:
	default:
		return fmt.Errorf("the server says %s", response.Status)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, agents.MaxRules+1))
	if err != nil {
		return err
	}
	if _, err := agents.TakeRules(data); err != nil {
		return err
	}
	// Without its tag the file is only read once more.
	_ = os.Remove(tag)
	if err := replaceKeptFile(file, data); err != nil {
		return err
	}
	if name := response.Header.Get("ETag"); name != "" && !strings.ContainsAny(name, "\r\n") {
		return replaceKeptFile(tag, []byte(name))
	}
	return nil
}
