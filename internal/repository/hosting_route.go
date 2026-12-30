package repository

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// HostingRoute says whose sign-in a repository on another machine is asked for
// at its Git server, and which network the requests go out from.
type HostingRoute string

const (
	// HostingRouteUsual is what a repository has that nobody chose for: on an SSH
	// host gh and glab run there, and everything else runs here.
	HostingRouteUsual HostingRoute = ""
	// HostingRouteMachine runs that machine's own gh or glab, with its own login.
	HostingRouteMachine HostingRoute = "machine"
	// HostingRouteThrough uses the access saved here, and connects from there.
	HostingRouteThrough HostingRoute = "through"
	// HostingRouteHere uses the access saved here, and connects from here.
	HostingRouteHere HostingRoute = "here"
)

// Valid says the route is one of those above.
func (r HostingRoute) Valid() bool {
	switch r {
	case HostingRouteUsual, HostingRouteMachine, HostingRouteThrough, HostingRouteHere:
		return true
	}
	return false
}

// errLoopbackThroughTool: gh and glab never use a proxy for an address of the
// computer they run on, so such a request would reach this computer instead.
var errLoopbackThroughTool = errors.New("gh and glab cannot be sent to localhost on another machine. Enter that machine's own name or address in Git setup")

// connectWSL is a seam for tests.
var connectWSL = sshworkspace.ConnectWSL

// hostingRoute is what a session needs to send requests by another machine. All
// of it is made when first used, and ends with the session.
type hostingRoute struct {
	mu     sync.Mutex
	chosen HostingRoute
	closed bool
	// distribution is the connection into a WSL one, which has no other.
	distribution *sshworkspace.Client
	transport    *http.Transport
	proxy        *hostingProxy
}

// SetHostingRoute chooses how the repository's hosting requests are made. Only a
// repository on another machine has a choice.
func (s *gitSession) SetHostingRoute(route HostingRoute) {
	if !route.Valid() || s.sshClient == nil && !s.inWSL() {
		route = HostingRouteUsual
	}
	s.route.mu.Lock()
	s.route.chosen = route
	s.route.mu.Unlock()
}

func (s *gitSession) hostingRouteInUse() HostingRoute {
	s.route.mu.Lock()
	defer s.route.mu.Unlock()
	return s.route.chosen
}

func (s *gitSession) inWSL() bool {
	return s.git != nil && s.git.RepoPaths != nil && isWSLDir(s.git.RepoPaths.WorktreePath())
}

// hostingToolThere says gh and glab run on the repository's own machine.
func (s *gitSession) hostingToolThere() bool {
	switch s.hostingRouteInUse() {
	case HostingRouteMachine:
		return true
	case HostingRouteUsual:
		return s.sshClient != nil && !s.containerWorkspace()
	}
	return false
}

// hostingMachine is the connection to the repository's machine.
func (s *gitSession) hostingMachine(ctx context.Context) (*sshworkspace.Client, error) {
	if s.sshClient != nil {
		return s.sshClient, nil
	}
	distribution, _, ok := WSLLocation(s.git.RepoPaths.WorktreePath())
	if !ok {
		return nil, errors.New("the repository is on this computer")
	}
	s.route.mu.Lock()
	defer s.route.mu.Unlock()
	if s.route.closed {
		return nil, net.ErrClosed
	}
	if client := s.route.distribution; client != nil {
		select {
		case <-client.Done():
			// The distribution was shut down since.
			_ = client.Close()
			s.route.distribution = nil
		default:
			return client, nil
		}
	}
	client, err := connectWSL(ctx, distribution)
	if err != nil {
		return nil, err
	}
	s.route.distribution = client
	return client, nil
}

func (s *gitSession) dialFromMachine(ctx context.Context, network, address string) (net.Conn, error) {
	client, err := s.hostingMachine(ctx)
	if err != nil {
		return nil, err
	}
	return client.DialContext(ctx, network, address)
}

// HostingTransport sends requests out from the repository's machine, or is nil
// where they go out from this one. No proxy set on this computer applies there.
func (s *gitSession) HostingTransport() http.RoundTripper {
	if transport := s.hostingTransport(); transport != nil {
		return transport
	}
	return nil
}

func (s *gitSession) hostingTransport() *http.Transport {
	s.route.mu.Lock()
	defer s.route.mu.Unlock()
	if s.route.chosen != HostingRouteThrough {
		return nil
	}
	return s.throughTransport()
}

// throughTransport is called with the route locked.
func (s *gitSession) throughTransport() *http.Transport {
	if s.route.transport == nil {
		s.route.transport = &http.Transport{
			DialContext: s.dialFromMachine, ForceAttemptHTTP2: true,
			TLSHandshakeTimeout: 15 * time.Second, IdleConnTimeout: 90 * time.Second, MaxIdleConns: 20,
		}
	}
	return s.route.transport
}

type hostingTransportKey struct{}

// routed makes the built-in clients' requests with ctx take the chosen way.
func (s *gitSession) routed(ctx context.Context) context.Context {
	if transport := s.hostingTransport(); transport != nil {
		return context.WithValue(ctx, hostingTransportKey{}, transport)
	}
	return ctx
}

// hostingClient is client, on the way ctx was given.
func hostingClient(ctx context.Context, client *http.Client) *http.Client {
	transport, ok := ctx.Value(hostingTransportKey{}).(*http.Transport)
	if !ok {
		return client
	}
	routed := *client
	routed.Transport = transport
	return &routed
}

type hostingProxyKey struct{}

// routedTool is routed for gh and glab, which take the way as a proxy's address.
// The environment names the server they will ask.
func (s *gitSession) routedTool(ctx context.Context, env []string) (context.Context, error) {
	if namesLoopback(env) {
		return ctx, errLoopbackThroughTool
	}
	s.route.mu.Lock()
	defer s.route.mu.Unlock()
	if s.route.closed {
		return ctx, net.ErrClosed
	}
	if s.route.proxy == nil {
		proxy, err := newHostingProxy(s.dialFromMachine)
		if err != nil {
			return ctx, err
		}
		s.route.proxy = proxy
	}
	return context.WithValue(ctx, hostingProxyKey{}, s.route.proxy.address()), nil
}

func namesLoopback(env []string) bool {
	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")
		switch name {
		case "GITLAB_REPO", "GITLAB_HOST", "GH_HOST":
		default:
			continue
		}
		if !strings.Contains(value, "://") {
			value = "https://" + value
		}
		parsed, err := url.Parse(value)
		if err != nil {
			continue
		}
		host := strings.ToLower(parsed.Hostname())
		if ip := net.ParseIP(host); host == "localhost" || ip != nil && ip.IsLoopback() {
			return true
		}
	}
	return false
}

// proxiedEnvironment replaces every proxy setting of environment by address.
func proxiedEnvironment(environment []string, address string) []string {
	result := make([]string, 0, len(environment)+2)
	for _, entry := range environment {
		name, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(name) {
		case "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY":
			continue
		}
		result = append(result, entry)
	}
	return append(result, "HTTPS_PROXY="+address, "HTTP_PROXY="+address)
}

// CheckHostingAccess is the function of that name by one of the ways this
// repository can take, whether or not it is the one in use.
func (s *gitSession) CheckHostingAccess(ctx context.Context, route HostingRoute, provider PullRequestProvider, env []string) (string, error) {
	switch route {
	case HostingRouteMachine:
		return s.checkMachineAccess(ctx, provider, env)
	case HostingRouteThrough:
		s.route.mu.Lock()
		ctx = context.WithValue(ctx, hostingTransportKey{}, s.throughTransport())
		s.route.mu.Unlock()
		if tool := pullRequestTool(provider); tool == "gh" || tool == "glab" {
			var err error
			if ctx, err = s.routedTool(ctx, env); err != nil {
				return "", err
			}
		}
	}
	return CheckHostingAccess(ctx, provider, env)
}

func (s *gitSession) checkMachineAccess(ctx context.Context, provider PullRequestProvider, env []string) (string, error) {
	tool := pullRequestTool(provider)
	if tool != "gh" && tool != "glab" {
		return "", errors.New("only gh and glab have a sign-in of their own")
	}
	output, err := s.runHostingThere(ctx, "", env, tool, []string{"api", "user"})
	if err != nil {
		if toolMissing(tool, output, err) {
			return "", fmt.Errorf("%w: install %s first", ErrPullRequestSetup, tool)
		}
		return "", fmt.Errorf("%s: %s", tool, RedactSecrets(firstUsefulLine(output, err.Error())))
	}
	return hostingUser(tool, output)
}

// withoutSecrets is what may be told to another machine: where to ask, never
// with which token.
func withoutSecrets(env []string) []string {
	var plain []string
	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")
		if value != "" && !strings.Contains(name, "TOKEN") && !strings.Contains(name, "PASSWORD") {
			plain = append(plain, entry)
		}
	}
	return plain
}

// runHostingThere runs gh or glab on the repository's machine, in dir.
func (s *gitSession) runHostingThere(ctx context.Context, dir string, env []string, program string, arguments []string) (string, error) {
	client, err := s.hostingMachine(ctx)
	if err != nil {
		return "", err
	}
	command := append([]string{program}, arguments...)
	if plain := withoutSecrets(env); len(plain) > 0 {
		command = append(append([]string{"env"}, plain...), command...)
	}
	if s.sshClient == nil {
		// Only the login shell of a distribution knows all of its programs.
		command = append([]string{"sh", "-lc", `exec "$0" "$@"`}, command...)
	}
	var stdout, stderr strings.Builder
	_, err = client.RunStreaming(ctx, sshworkspace.ExecOptions{Dir: dir, Stdin: hostingInput(ctx), Stdout: &stdout, Stderr: &stderr},
		command[0], command[1:]...)
	return hostingText(stdout.String(), stderr.String(), err), err
}

// hostingFolderThere is the working tree as its own machine names it.
func (s *gitSession) hostingFolderThere() string {
	root := s.git.RepoPaths.WorktreePath()
	if _, dir, ok := WSLLocation(root); ok && s.sshClient == nil {
		return dir
	}
	return root
}

func (s *gitSession) closeHostingRoute() {
	s.route.mu.Lock()
	distribution, transport, proxy := s.route.distribution, s.route.transport, s.route.proxy
	s.route.closed, s.route.distribution, s.route.proxy = true, nil, nil
	s.route.mu.Unlock()
	if transport != nil {
		transport.CloseIdleConnections()
	}
	if proxy != nil {
		proxy.close()
	}
	if distribution != nil {
		_ = distribution.Close()
	}
}

// hostingProxy lets a program on this computer connect from another machine. It
// listens on this computer only, and only for who has its password, which is
// new each time. HTTPS stays sealed between the program and the server.
type hostingProxy struct {
	server   *http.Server
	host     string
	password string
	forward  *http.Transport
	dial     func(ctx context.Context, network, address string) (net.Conn, error)
	ctx      context.Context
	cancel   context.CancelFunc
}

const hostingProxyUser = "lazygitgo"

func newHostingProxy(dial func(context.Context, string, string) (net.Conn, error)) (*hostingProxy, error) {
	var random [24]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p := &hostingProxy{host: listener.Addr().String(), password: hex.EncodeToString(random[:]), dial: dial,
		forward: &http.Transport{DialContext: dial, IdleConnTimeout: 90 * time.Second, DisableCompression: true}}
	p.ctx, p.cancel = context.WithCancel(context.Background())
	p.server = &http.Server{Handler: p, ReadHeaderTimeout: 30 * time.Second}
	safego.Go(func() { _ = p.server.Serve(listener) })
	return p, nil
}

func (p *hostingProxy) address() string {
	return (&url.URL{Scheme: "http", User: url.UserPassword(hostingProxyUser, p.password), Host: p.host}).String()
}

func (p *hostingProxy) close() {
	p.cancel()
	_ = p.server.Close()
	p.forward.CloseIdleConnections()
}

func (p *hostingProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte(hostingProxyUser+":"+p.password))
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Proxy-Authorization")), []byte(want)) != 1 {
		w.Header().Set("Proxy-Authenticate", `Basic realm="lazygitGo"`)
		http.Error(w, "this proxy is lazygitGo's own", http.StatusProxyAuthRequired)
		return
	}
	r.Header.Del("Proxy-Authorization")
	r.Header.Del("Proxy-Connection")
	if r.Method == http.MethodConnect {
		p.tunnel(w, r)
		return
	}
	if r.URL.Scheme != "http" || r.URL.Host == "" {
		http.Error(w, "not a request for a proxy", http.StatusBadRequest)
		return
	}
	request := r.Clone(r.Context())
	request.RequestURI = ""
	response, err := p.forward.RoundTrip(request)
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, sshworkspace.ErrForwardingRefused) {
			// glab tries for long after a 502, and this will not change.
			status = http.StatusForbidden
		}
		http.Error(w, err.Error(), status)
		return
	}
	defer response.Body.Close()
	for name, values := range response.Header {
		w.Header()[name] = values
	}
	w.WriteHeader(response.StatusCode)
	_, _ = io.Copy(w, response.Body)
}

func (p *hostingProxy) tunnel(w http.ResponseWriter, r *http.Request) {
	there, dialError := p.dial(r.Context(), "tcp", r.Host)
	if dialError == nil {
		defer there.Close()
	}
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "cannot connect", http.StatusInternalServerError)
		return
	}
	here, buffered, err := hijacker.Hijack()
	if err != nil {
		return
	}
	defer here.Close()
	if dialError != nil {
		// gh and glab show nothing of a refusal but the words of its first line.
		words := strings.Join(strings.Fields(dialError.Error()), " ")
		_, _ = fmt.Fprintf(here, "HTTP/1.1 502 %s\r\nContent-Length: 0\r\nConnection: close\r\n\r\n", words)
		return
	}
	if _, err := io.WriteString(here, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
		return
	}
	stop := context.AfterFunc(p.ctx, func() { _ = here.Close(); _ = there.Close() })
	defer stop()
	var copies sync.WaitGroup
	copies.Go(func() {
		defer safego.Recover()
		_, _ = io.Copy(there, buffered)
		closeWrite(there)
	})
	_, _ = io.Copy(here, there)
	closeWrite(here)
	// The program ends its side when it has read the answer, or is gone.
	_ = here.SetReadDeadline(time.Now().Add(5 * time.Second))
	copies.Wait()
}

func closeWrite(conn net.Conn) {
	if half, ok := conn.(interface{ CloseWrite() error }); ok {
		_ = half.CloseWrite()
	}
}
