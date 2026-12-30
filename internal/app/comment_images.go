package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"image"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// The pictures in descriptions and comments. A hosting page pastes them as HTML
// <img> tags, which the Markdown view shows as text, and a private project's
// are readable only with its access.

const (
	commentImageLimit   = 10 << 20
	commentImagePixels  = 40_000_000
	commentImageTimeout = 30 * time.Second
)

var (
	imgTag     = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	imgSrc     = regexp.MustCompile(`(?is)\ssrc\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	imgAlt     = regexp.MustCompile(`(?is)\salt\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	imgWrapper = regexp.MustCompile(`(?i)</?(?:p|div|a|picture|source)\b[^>]*>`)
	videoTag   = regexp.MustCompile(`(?is)<video\b[^>]*>.*?</video>|<video\b[^>]*/>`)
	tagTitle   = regexp.MustCompile(`(?is)\stitle\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	videoImage = regexp.MustCompile(`!(\[(?:\\.|[^\[\]\\])*\]\(<?[^\s()<>]+(?i:\.(?:mp4|m4v|mov|webm|ogv|mp3|m4a|ogg|wav|flac))>?\))`)
	codeSpans  = regexp.MustCompile("(?ms)^[ \t]*```.*?(?:^[ \t]*```[ \t]*$|\\z)|^[ \t]*~~~.*?(?:^[ \t]*~~~[ \t]*$|\\z)|`[^`\n]*`")
)

// outsideCode has convert write anew what of text is no code.
func outsideCode(text string, convert func(string) string) string {
	var out strings.Builder
	at := 0
	for _, code := range codeSpans.FindAllStringIndex(text, -1) {
		out.WriteString(convert(text[at:code[0]]))
		out.WriteString(text[code[0]:code[1]])
		at = code[1]
	}
	out.WriteString(convert(text[at:]))
	return out.String()
}

// videosAsLinks gives a video or a sound of a text, which the page plays, as a
// link that opens it.
func videosAsLinks(text string) string {
	if !strings.Contains(text, "![") && !strings.Contains(text, "<") {
		return text
	}
	return outsideCode(text, func(part string) string {
		part = videoTag.ReplaceAllStringFunc(part, func(tag string) string {
			src := imgSrc.FindStringSubmatch(tag)
			if src == nil || src[1]+src[2] == "" {
				return tag
			}
			name := "video"
			if title := tagTitle.FindStringSubmatch(tag); title != nil && title[1]+title[2] != "" {
				name = strings.NewReplacer("[", "(", "]", ")").Replace(html.UnescapeString(title[1] + title[2]))
			}
			return "[" + name + "](<" + html.UnescapeString(src[1]+src[2]) + ">)"
		})
		return videoImage.ReplaceAllString(part, "$1")
	})
}

// htmlImagesToMarkdown turns <img> tags into Markdown images, outside code.
func htmlImagesToMarkdown(text string) string {
	if !strings.Contains(text, "<") {
		return text
	}
	return outsideCode(text, func(part string) string {
		lines := strings.Split(part, "\n")
		for i, line := range lines {
			if !imgTag.MatchString(line) {
				continue
			}
			// A wrapping paragraph or link would keep the line an HTML block.
			line = strings.TrimSpace(imgWrapper.ReplaceAllString(line, ""))
			lines[i] = imgTag.ReplaceAllStringFunc(line, func(tag string) string {
				src := imgSrc.FindStringSubmatch(tag)
				if src == nil {
					return tag
				}
				address := html.UnescapeString(src[1] + src[2])
				if address == "" || strings.ContainsAny(address, "<> \n") {
					return tag
				}
				alt := "image"
				if found := imgAlt.FindStringSubmatch(tag); found != nil && found[1]+found[2] != "" {
					alt = strings.NewReplacer("[", "(", "]", ")").Replace(html.UnescapeString(found[1] + found[2]))
				}
				return "![" + alt + "](<" + address + ">)"
			})
		}
		return strings.Join(lines, "\n")
	})
}

// pictureCache holds the pictures read last, up to pictureCacheLimit bytes.
type pictureCache struct {
	mu   sync.Mutex
	data map[string][]byte
	// order has the oldest first.
	order []string
	size  int
}

const pictureCacheLimit = 32 << 20

func (p *pictureCache) get(key string) ([]byte, bool) {
	if p == nil {
		return nil, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	data, ok := p.data[key]
	return data, ok
}

func (p *pictureCache) clear() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.data, p.order, p.size = nil, nil, 0
}

func (p *pictureCache) add(key string, data []byte) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.data == nil {
		p.data = map[string][]byte{}
	}
	if _, ok := p.data[key]; ok {
		return
	}
	p.data[key] = data
	p.order = append(p.order, key)
	for p.size += len(data); p.size > pictureCacheLimit; p.order = p.order[1:] {
		p.size -= len(p.data[p.order[0]])
		delete(p.data, p.order[0])
	}
}

// hostingAttachments is the session that can read a server's attached files.
type hostingAttachments interface {
	HostingAttachment(context.Context, string) ([]byte, error)
}

// commentImages loads the pictures of one conversation. It holds no app state:
// the Markdown view calls it from its own goroutines.
type commentImages struct {
	ctx     context.Context
	session hostingAttachments
	// page is the address of the issue or request, which places relative ones.
	page string
	// signed gives an address that needs no login in place of one that does.
	signed map[string]string
	client *http.Client
	// drafts has the pictures of a comment that is still being posted.
	drafts *draftFileStore
	// seen keeps those already read: a conversation is read again after every
	// comment, and its pictures do not change.
	seen *pictureCache
}

var commentImageClient = &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) > 5 || req.URL.Scheme != "https" && req.URL.Host != via[0].URL.Host {
		return errors.New("redirect refused")
	}
	return nil
}}

// load runs on a goroutine of the Markdown view's.
func (c commentImages) load(address string) (source ui.ImageSource, err error) {
	defer safego.Catch(&err)
	ctx, cancel := context.WithTimeout(c.ctx, commentImageTimeout)
	defer cancel()
	key := c.page + "\n" + address
	data, known := c.seen.get(key)
	if !known {
		var err error
		if data, err = c.read(ctx, address); err != nil {
			return nil, err
		}
		c.seen.add(key, data)
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil && int64(config.Width)*int64(config.Height) > commentImagePixels {
		return nil, errors.New("the image is too large")
	}
	// A badge is a drawing, and a recording of the screen moves.
	picture, err := decodeMarkdownPicture(data)
	return picture.source, err
}

func (c commentImages) read(ctx context.Context, address string) ([]byte, error) {
	if c.drafts != nil {
		if file, ok := c.drafts.get(address); ok {
			return file.read()
		}
	}
	if signed := c.signed[address]; signed != "" {
		return c.fetch(ctx, signed)
	}
	page, err := url.Parse(c.page)
	if err != nil {
		return nil, err
	}
	ref, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	// A file uploaded to this server is asked for with the server's access.
	// Forgejo writes its own idea of its host name, so Gitea's path decides.
	own := ref.Host == "" || strings.EqualFold(ref.Host, page.Host) || strings.HasPrefix(ref.Path, "/attachments/")
	if own && c.session != nil {
		asked := ref.EscapedPath()
		if ref.Opaque != "" {
			asked = address
		}
		if data, err := c.session.HostingAttachment(ctx, asked); err == nil {
			return data, nil
		}
	}
	full, err := url.Parse(hostedLink(c.page, address))
	if err != nil {
		return nil, err
	}
	// Plain http only where the server itself is reached by it.
	if full.Scheme != "https" && !(full.Scheme == "http" && strings.EqualFold(full.Host, page.Host)) {
		return nil, errors.New("the image address is not secure")
	}
	return c.fetch(ctx, full.String())
}

var (
	gitlabUploadLink    = regexp.MustCompile(`^/uploads/[0-9a-f]{32}/`)
	giteaAttachmentLink = regexp.MustCompile(`^/attachments/[0-9a-fA-F-]{36}$`)
	bitbucketFileLink   = regexp.MustCompile(`^attachment:[0-9]+/([0-9]+)$`)
	bitbucketServerPage = regexp.MustCompile(`^(.*)/(projects|users)/([^/]+)/repos/([^/]+)/`)
)

// hostedLink is a link of a request or an issue as a browser opens it. page is
// the address of the one it is written in: a server gives its own files, and
// more, without theirs.
func hostedLink(page, link string) string {
	base, err := url.Parse(page)
	if err != nil {
		return link
	}
	switch {
	case gitlabUploadLink.MatchString(link):
		// GitLab gives an upload relative to the project.
		if project, _, ok := strings.Cut(page, "/-/"); ok {
			return project + link
		}
	case giteaAttachmentLink.MatchString(link):
		// The server may be under a path: owner/name/pulls/1 is what follows it.
		if parts := strings.Split(strings.Trim(base.Path, "/"), "/"); len(parts) > 4 {
			base.Path = "/" + strings.Join(parts[:len(parts)-4], "/") + link
			return base.String()
		}
	case bitbucketFileLink.MatchString(link):
		at := bitbucketServerPage.FindStringSubmatch(page)
		if at == nil {
			return link
		}
		project := at[3]
		if at[2] == "users" {
			project = "~" + project
		}
		return at[1] + "/rest/api/1.0/projects/" + project + "/repos/" + at[4] + "/attachments/" + bitbucketFileLink.FindStringSubmatch(link)[1]
	}
	target, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return link
	}
	return base.ResolveReference(target).String()
}

// fetch reads a public address, sending no credentials.
func (c commentImages) fetch(ctx context.Context, address string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "lazygitGo")
	client := c.client
	if client == nil {
		client = commentImageClient
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, commentImageLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > commentImageLimit {
		return nil, errors.New("the image is too large")
	}
	return data, nil
}

func (a *app) commentImages(ctx context.Context, page string, signed map[string]string) commentImages {
	session, _ := a.session.(hostingAttachments)
	client := commentImageClient
	if routed, ok := a.session.(interface{ HostingTransport() http.RoundTripper }); ok {
		// Pictures of a server that only the repository's machine can reach.
		if transport := routed.HostingTransport(); transport != nil {
			through := *client
			through.Transport = transport
			client = &through
		}
	}
	return commentImages{ctx: ctx, client: client, session: session, page: page, signed: signed, drafts: &a.draftFiles, seen: &a.commentPictures}
}
