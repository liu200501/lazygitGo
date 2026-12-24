package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// softwareProxy is the proxy the app's own HTTP requests use, written from
// Settings and read by every request that goes through the default transport.
// A nil value falls back to the environment.
var softwareProxy atomic.Pointer[url.URL]

// proxyEnvNames are the variables child processes read to find a proxy. They
// are only changed in this process: nothing is written to the system or user
// environment, and the values inherited at launch return when the setting is
// cleared.
var proxyEnvNames = []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"}

var proxyEnvironment = struct {
	once      sync.Once
	originals map[string]*string
}{}

func init() {
	if transport, ok := http.DefaultTransport.(*http.Transport); ok {
		transport.Proxy = proxyForRequest
	}
}

// proxyForRequest chooses the configured software proxy, then the process
// environment, for a request made with the default transport.
func proxyForRequest(request *http.Request) (*url.URL, error) {
	if proxy := softwareProxy.Load(); proxy != nil {
		return proxy, nil
	}
	return http.ProxyFromEnvironment(request)
}

func captureProxyEnvironment() {
	proxyEnvironment.once.Do(func() {
		proxyEnvironment.originals = make(map[string]*string, len(proxyEnvNames))
		for _, name := range proxyEnvNames {
			if value, ok := os.LookupEnv(name); ok {
				copied := value
				proxyEnvironment.originals[name] = &copied
			} else {
				proxyEnvironment.originals[name] = nil
			}
		}
	})
}

func writeProxyEnvironment(value string) {
	for _, name := range proxyEnvNames {
		_ = os.Setenv(name, value)
	}
}

func restoreProxyEnvironment() {
	for _, name := range proxyEnvNames {
		if original := proxyEnvironment.originals[name]; original != nil {
			_ = os.Setenv(name, *original)
		} else {
			_ = os.Unsetenv(name)
		}
	}
}

// normalizeProxyAddress checks a proxy typed in Settings and fills the
// default http:// scheme when none was given. It returns "" for a blank value.
func normalizeProxyAddress(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", nil
	}
	if !strings.Contains(value, "://") {
		value = "http://" + value
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || parsed.Hostname() == "" {
		return "", errors.New("proxy must look like http://host:port or socks5://host:port")
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https", "socks5", "socks5h":
	default:
		return "", errors.New("proxy scheme must be http, https, or socks5")
	}
	if parsed.Path != "" && parsed.Path != "/" {
		return "", errors.New("proxy address must not contain a path")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("proxy address must not contain a query or fragment")
	}
	if port := parsed.Port(); port != "" {
		number, err := strconv.Atoi(port)
		if err != nil || number < 1 || number > 65535 {
			return "", errors.New("proxy port must be between 1 and 65535")
		}
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	return parsed.String(), nil
}

// applySoftwareProxy makes the normalized proxy the app's proxy and exports
// it to child processes. An empty value clears the proxy and restores the
// environment the process started with.
func applySoftwareProxy(raw string) error {
	normalized, err := normalizeProxyAddress(raw)
	if err != nil {
		return err
	}
	captureProxyEnvironment()
	if normalized == "" {
		softwareProxy.Store(nil)
		restoreProxyEnvironment()
		return nil
	}
	parsed, err := url.Parse(normalized)
	if err != nil {
		return err
	}
	softwareProxy.Store(parsed)
	writeProxyEnvironment(normalized)
	return nil
}

// detectedGitProxy is the proxy Git's global configuration currently holds.
type detectedGitProxy struct {
	Value  string
	Source string
}

func gitConfigGet(ctx context.Context, key string) (string, error) {
	commandCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(commandCtx, "git", "config", "--global", "--get", key).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

// detectGitGlobalProxy reads the proxy Git's global configuration already has,
// preferring http.proxy and falling back to https.proxy.
func detectGitGlobalProxy(ctx context.Context) detectedGitProxy {
	if value, err := gitConfigGet(ctx, "http.proxy"); err == nil && value != "" {
		return detectedGitProxy{Value: value, Source: "http.proxy"}
	}
	if value, err := gitConfigGet(ctx, "https.proxy"); err == nil && value != "" {
		return detectedGitProxy{Value: value, Source: "https.proxy"}
	}
	return detectedGitProxy{}
}

// applyGitProxy writes the proxy to Git's global http.proxy and https.proxy
// configuration, or unsets both when the value is empty.
func applyGitProxy(ctx context.Context, raw string) error {
	normalized, err := normalizeProxyAddress(raw)
	if err != nil {
		return err
	}
	if normalized == "" {
		for _, key := range []string{"http.proxy", "https.proxy"} {
			commandCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := exec.CommandContext(commandCtx, "git", "config", "--global", "--unset-all", key).Run()
			cancel()
			if err != nil && gitConfigExitCode(err) != 5 {
				return fmt.Errorf("git config --unset-all %s: %w", key, err)
			}
		}
		return nil
	}
	for _, key := range []string{"http.proxy", "https.proxy"} {
		commandCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		output, err := exec.CommandContext(commandCtx, "git", "config", "--global", key, normalized).CombinedOutput()
		cancel()
		if err != nil {
			detail := strings.TrimSpace(string(output))
			if detail != "" {
				return fmt.Errorf("git config %s: %s", key, detail)
			}
			return fmt.Errorf("git config %s: %w", key, err)
		}
	}
	return nil
}

func gitConfigExitCode(err error) int {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}
