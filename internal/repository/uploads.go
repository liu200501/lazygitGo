package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// UploadLimit is the largest file the app adds to a comment. Most servers take
// less, and say so.
const UploadLimit = 50 << 20

// githubPictureLimit is GitHub's own. Its limit of videos depends on the plan.
const githubPictureLimit = 10 << 20

// UploadRefusal is why a file cannot be added to a comment, in the app's own
// words.
type UploadRefusal string

func (r UploadRefusal) Error() string { return string(r) }

const (
	UploadNoServer       UploadRefusal = "This repository has no server that takes files"
	UploadNoToken        UploadRefusal = "Add an access token in Git setup to add files"
	UploadOverSSH        UploadRefusal = "Files can be added from a local or container workspace, not over SSH"
	UploadGerrit         UploadRefusal = "Gerrit keeps no files with its comments"
	UploadBitbucketCloud UploadRefusal = "Bitbucket Cloud takes no files from apps. Add them on its web page"
	UploadEnterprise     UploadRefusal = "GitHub Enterprise Server takes no files from apps. Add them on its web page"
	UploadMediaOnly      UploadRefusal = "GitHub takes PNG, JPEG, GIF, WebP and SVG pictures and MP4, MOV and WebM videos from apps. Add other files on its web page"
	UploadNeedsWrite     UploadRefusal = "GitHub takes files from apps only with write access to the repository. Add them on its web page"
	UploadType           UploadRefusal = "The server does not take files of this type"
	UploadTooLarge       UploadRefusal = "The file is larger than the server takes"
	UploadOver50MB       UploadRefusal = "The file must be at most 50 MB"
	UploadEmpty          UploadRefusal = "The file is empty"
	UploadOff            UploadRefusal = "This server has files in comments turned off"
	UploadNotAFile       UploadRefusal = "Only files can be added, not folders"
	UploadNotAPicture    UploadRefusal = "This is not a picture that can be shown"
	UploadGone           UploadRefusal = "The file is no longer there. Add it again"
)

// UploadKinds is what can be added to a comment.
type UploadKinds int

const (
	UploadsNothing UploadKinds = iota
	// UploadsMedia are pictures and videos.
	UploadsMedia
	UploadsFiles
)

// HostedFile is an uploaded file, as a comment names it.
type HostedFile struct {
	Address string
	// Playing is the Markdown that has the server's page play a video in
	// place of a link to it.
	Playing string
}

// HostingUploads says what can be added to a comment from here, by
// HostingUpload or HostingAttach, without asking the server.
func (s *gitSession) HostingUploads(ctx context.Context) UploadKinds {
	switch tool, refusal := s.uploadTool(ctx); {
	case refusal != "":
		return UploadsNothing
	case tool == "gh":
		return UploadsMedia
	}
	return UploadsFiles
}

// uploadTool is the tool that uploads, or why there is none. gh and glab read
// the file from a disk, so they have to run on this machine; the app speaks to
// the other servers itself.
func (s *gitSession) uploadTool(ctx context.Context) (string, UploadRefusal) {
	tool, err := s.PullRequestTool(ctx)
	if err != nil {
		return "", UploadNoServer
	}
	token := ""
	switch tool {
	case "gh", "glab":
		if s.hostingToolThere() {
			return "", UploadOverSSH
		}
		if tool == "gh" {
			s.hostingHintsMu.Lock()
			host := environmentValue(s.hostingEnv, "GH_HOST")
			s.hostingHintsMu.Unlock()
			if host != "" && !githubTakesUploads(host) {
				return "", UploadEnterprise
			}
		}
		return tool, ""
	case GiteaTool:
		token = s.giteaTarget().token
	case BitbucketServerTool:
		token = s.bitbucketTarget().token
	case BitbucketCloudTool:
		return "", UploadBitbucketCloud
	default:
		return "", UploadGerrit
	}
	if token == "" {
		return "", UploadNoToken
	}
	return tool, ""
}

// HostingAccepts says why a file cannot be added to a comment, or nil where the
// server is to say. It may ask the server for its rules.
func (s *gitSession) HostingAccepts(ctx context.Context, name string, size int64) error {
	tool, refusal := s.uploadTool(ctx)
	switch {
	case refusal != "":
		return refusal
	case size == 0:
		return UploadEmpty
	case size > UploadLimit:
		return UploadOver50MB
	case tool == "gh" && mediaType(name) == "":
		return UploadMediaOnly
	case tool == "gh" && size > githubPictureLimit && strings.HasPrefix(mediaType(name), "image/"):
		return UploadTooLarge
	case tool != GiteaTool:
		return nil
	}
	output, err := sendGitea(s.routed(ctx), s.giteaTarget(), http.MethodGet, "settings/attachment", "", nil)
	if err != nil {
		return ctx.Err()
	}
	var rules struct {
		Enabled *bool  `json:"enabled"`
		Types   string `json:"allowed_types"`
		// MaxSize is in megabytes.
		MaxSize int64 `json:"max_size"`
	}
	if json.Unmarshal([]byte(output), &rules) != nil {
		return nil
	}
	switch {
	case rules.Enabled != nil && !*rules.Enabled:
		return UploadOff
	case rules.MaxSize > 0 && size > rules.MaxSize<<20:
		return UploadTooLarge
	case !extensionTaken(rules.Types, name):
		return UploadType
	}
	return nil
}

// extensionTaken says a list as Gitea's, of extensions and of media types, may
// have the file: what is in one of the media types only the server tells.
func extensionTaken(list, name string) bool {
	extension := strings.ToLower(filepath.Ext(name))
	for _, taken := range strings.Split(strings.ToLower(list), ",") {
		taken = strings.TrimSpace(taken)
		if taken == "" && list == "" || taken != "" && taken == extension || strings.Contains(taken, "/") {
			return true
		}
	}
	return false
}

// HostingUpload stores a file on the repository's server, as pasting one in the
// web page does.
func (s *gitSession) HostingUpload(ctx context.Context, name string, data []byte) (HostedFile, error) {
	tool, refusal := s.uploadTool(ctx)
	if refusal != "" {
		return HostedFile{}, refusal
	}
	if len(data) == 0 {
		return HostedFile{}, UploadEmpty
	}
	name = uploadName(name)
	switch tool {
	case BitbucketServerTool:
		return s.uploadToBitbucket(ctx, name, data)
	case GiteaTool:
		return HostedFile{}, errors.New("this server takes a file only onto what is posted")
	}
	dir, err := os.MkdirTemp("", "lazygitgo-upload-*")
	if err != nil {
		return HostedFile{}, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, name)
	if err := os.WriteFile(file, data, 0o600); err != nil {
		return HostedFile{}, err
	}
	if tool == "glab" {
		output, err := s.runHosting(ctx, tool, []string{"api", "--method", "POST", "projects/:fullpath/uploads", "--form", "file=@" + file})
		if err != nil {
			return HostedFile{}, uploadRefused(err)
		}
		address, err := uploadedAddress(output)
		stored := HostedFile{Address: address}
		if video := mediaType(name); strings.HasPrefix(video, "video/") {
			stored.Playing = "![" + strings.TrimSuffix(name, filepath.Ext(name)) + "](" + address + ")"
		}
		return stored, err
	}
	contentType := mediaType(name)
	if contentType == "" {
		return HostedFile{}, UploadMediaOnly
	}
	output, err := s.runHosting(ctx, tool, []string{"api", "repos/{owner}/{repo}"})
	if err != nil {
		return HostedFile{}, err
	}
	var repository struct {
		ID      int64  `json:"id"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.Unmarshal([]byte(output), &repository); err != nil || repository.ID <= 0 {
		return HostedFile{}, errors.New("could not tell which repository to upload to")
	}
	endpoint, err := githubUploadEndpoint(repository.HTMLURL)
	if err != nil {
		return HostedFile{}, err
	}
	query := url.Values{"name": {name}, "content_type": {contentType}, "repository_id": {strconv.FormatInt(repository.ID, 10)}}
	output, err = s.runHosting(ctx, tool, []string{"api", "--method", "POST", endpoint + "?" + query.Encode(),
		"--input", file, "-H", "Content-Type: application/octet-stream", "-H", "Accept: application/vnd.github+json"})
	if err != nil {
		// The endpoint answers 404 rather than 403 to access that cannot write.
		if strings.Contains(err.Error(), "404") {
			return HostedFile{}, fmt.Errorf("%w: %w", UploadNeedsWrite, err)
		}
		return HostedFile{}, uploadRefused(err)
	}
	address, err := uploadedAddress(output)
	stored := HostedFile{Address: address}
	if strings.HasPrefix(contentType, "video/") {
		// GitHub plays a video whose address is alone in its line.
		stored.Playing = address
	}
	return stored, err
}

// uploadName is a file's name for a server: its own, without what would end
// the header or the Markdown that names it.
func uploadName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || strings.ContainsRune(`/\"`, r) {
			return '_'
		}
		return r
	}, filepath.Base(name))
	if name == "" || name == "." || name == ".." {
		return "file"
	}
	return name
}

// uploadRefused names the reason of a refusal the servers word in their own way.
func uploadRefused(err error) error {
	text := strings.ToLower(err.Error())
	for _, words := range []string{"http 413", "too large", "too big", "entity too large", "maximum size", "max size"} {
		if strings.Contains(text, words) {
			return fmt.Errorf("%w: %w", UploadTooLarge, err)
		}
	}
	return err
}

// githubTakesUploads says a host is github.com or a ghe.com tenant. Enterprise
// Server has no address for uploads.
func githubTakesUploads(host string) bool {
	host = strings.ToLower(host)
	return host == "github.com" || strings.HasSuffix(host, ".ghe.com")
}

// githubUploadEndpoint is the upload address of the service a repository's page
// is on.
func githubUploadEndpoint(page string) (string, error) {
	parsed, err := url.Parse(page)
	if err != nil {
		return "", err
	}
	host := strings.ToLower(parsed.Hostname())
	if !githubTakesUploads(host) {
		return "", UploadEnterprise
	}
	return "https://uploads." + host + "/user-attachments/assets", nil
}

func uploadedAddress(output string) (string, error) {
	var answer struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal([]byte(output), &answer); err != nil || answer.URL == "" {
		return "", errors.New("the server did not say where it put the file")
	}
	return answer.URL, nil
}

// mediaTypes are the pictures and videos the services show in a comment.
var mediaTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".svg": "image/svg+xml",
	".mp4": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm",
}

func mediaType(name string) string { return mediaTypes[strings.ToLower(filepath.Ext(name))] }

// MediaExtensions are the endings of the pictures and videos a comment shows.
func MediaExtensions() []string {
	var extensions []string
	for extension := range mediaTypes {
		extensions = append(extensions, strings.TrimPrefix(extension, "."))
	}
	slices.Sort(extensions)
	return extensions
}

// fileForm is a form with one file in it.
func fileForm(field, name string, data []byte) (contentType string, form []byte, err error) {
	kind := mediaType(name)
	if kind == "" {
		kind = "application/octet-stream"
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {mime.FormatMediaType("form-data", map[string]string{"name": field, "filename": name})},
		"Content-Type":        {kind},
	})
	if err != nil {
		return "", nil, err
	}
	if _, err := part.Write(data); err != nil {
		return "", nil, err
	}
	if err := writer.Close(); err != nil {
		return "", nil, err
	}
	return writer.FormDataContentType(), body.Bytes(), nil
}

// uploadToBitbucket stores a file with the repository on Data Center, whose
// comments name it by the numbers of both.
func (s *gitSession) uploadToBitbucket(ctx context.Context, name string, data []byte) (HostedFile, error) {
	ctx = s.routed(ctx)
	target := s.bitbucketTarget()
	output, _, err := sendBitbucket(ctx, target, http.MethodGet, "{repository}", "", nil)
	if err != nil {
		return HostedFile{}, err
	}
	var repository struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(output), &repository); err != nil || repository.ID <= 0 {
		return HostedFile{}, errors.New("could not tell which repository to upload to")
	}
	contentType, form, err := fileForm("file", name, data)
	if err != nil {
		return HostedFile{}, err
	}
	if output, _, err = sendBitbucket(ctx, target, http.MethodPost, "{repository}/attachments", contentType, form); err != nil {
		return HostedFile{}, uploadRefused(err)
	}
	type attachment struct {
		ID json.Number `json:"id"`
	}
	var answer struct {
		attachment
		Attachments []attachment `json:"attachments"`
	}
	if err := json.Unmarshal([]byte(output), &answer); err != nil {
		return HostedFile{}, errors.New("the server did not say where it put the file")
	}
	id := answer.ID.String()
	if id == "" && len(answer.Attachments) > 0 {
		id = answer.Attachments[0].ID.String()
	}
	if id == "" {
		return HostedFile{}, errors.New("the server did not say where it put the file")
	}
	return HostedFile{Address: fmt.Sprintf("attachment:%d/%s", repository.ID, id)}, nil
}

// HostingAttaches says files go through HostingAttach, onto what was posted.
func (s *gitSession) HostingAttaches(ctx context.Context) bool {
	tool, err := s.PullRequestTool(ctx)
	return err == nil && tool == GiteaTool
}

// HostingAttach adds a file to the issue or comment of a Gitea or Forgejo
// server that endpoint is the assets of, and returns the attachment's id.
func (s *gitSession) HostingAttach(ctx context.Context, endpoint, name string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", UploadEmpty
	}
	contentType, form, err := fileForm("attachment", uploadName(name), data)
	if err != nil {
		return "", err
	}
	output, err := sendGitea(s.routed(ctx), s.giteaTarget(), http.MethodPost, endpoint, contentType, form)
	if err != nil {
		if text := err.Error(); strings.Contains(text, "forbidden file extension") || strings.Contains(text, "not allowed to be uploaded") {
			return "", fmt.Errorf("%w: %w", UploadType, err)
		}
		return "", uploadRefused(err)
	}
	var answer struct {
		UUID string `json:"uuid"`
	}
	if err := json.Unmarshal([]byte(output), &answer); err != nil || answer.UUID == "" {
		return "", errors.New("the server did not say where it put the file")
	}
	return answer.UUID, nil
}
