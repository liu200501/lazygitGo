package app

import (
	"errors"
	neturl "net/url"
	"path"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

// markdownMedia opens the videos and sounds the preview's document names, for
// mdeditor to show with their controls. base is the document's folder and root
// the repository's, empty without one. One on the web opens too.
func markdownMedia(base, root string) func(string) (*ui.VideoPlayer, error) {
	return func(link string) (*ui.VideoPlayer, error) {
		if strings.HasPrefix(link, "https://") {
			// The editor asks for one as it comes into view, or once the reader
			// pressed its card (MarkdownWebMediaOff).
			address, err := neturl.Parse(link)
			if err != nil {
				return nil, nil
			}
			switch strings.ToLower(path.Ext(address.Path)) {
			case ".m3u8", ".m3u", ".mpd":
				return nil, nil // a playlist names other addresses to fetch
			case ".mp3", ".m4a", ".aac", ".wav", ".flac", ".ogg", ".opus":
				return video.OpenAudioURL(link)
			}
			return video.OpenURL(link)
		}
		name, sound, ok := markdownMediaFile(base, root, link)
		switch {
		case !ok:
			// The paragraph stays as it is written.
			return nil, nil
		case sound:
			return video.OpenAudio(name)
		}
		return video.Open(name)
	}
}

// markdownFullScreen follows a video filling the preview with the window, and
// leaves full screen after it only when it was this that entered it.
func (a *app) markdownFullScreen() func(bool) {
	entered := false
	return func(on bool) {
		switch {
		case a.window == nil:
		case on && !a.window.IsFullScreen():
			entered = true
			a.window.SetFullScreen(true)
		case !on && entered:
			entered = false
			a.window.SetFullScreen(false)
		}
	}
}

// markdownMediaFile returns the file a link to a video or a sound plays. A
// document is shown as soon as it is opened, so it reaches less than a picture
// does: a relative link to a file of the repository, or of its own folder
// outside one, links followed. Nothing is fetched, and a playlist, which can
// name addresses to fetch, is not played.
func markdownMediaFile(base, root, link string) (name string, sound, ok bool) {
	if base == "" || strings.Contains(link, ":") || filepath.IsAbs(link) || strings.HasPrefix(link, "/") {
		return "", false, false
	}
	local, _, _ := strings.Cut(link, "#")
	local, _, _ = strings.Cut(local, "?")
	if unescaped, err := neturl.PathUnescape(local); err == nil {
		local = unescaped
	}
	switch strings.ToLower(filepath.Ext(local)) {
	case ".mp4", ".m4v", ".mov", ".webm", ".mkv":
	case ".mp3", ".m4a", ".aac", ".wav", ".flac", ".ogg", ".opus":
		sound = true
	default:
		return "", false, false
	}
	found, err := markdownLocalPath(base, link)
	if err != nil {
		return "", false, false
	}
	bound := base
	if root != "" && markdownWithin(root, base) == nil {
		bound = root
	}
	name, err = filepath.EvalSymlinks(found)
	if err != nil || markdownWithin(bound, name) != nil {
		return "", false, false
	}
	return name, sound, true
}

// markdownWithin returns an error unless name, its links followed, is folder or
// inside it.
func markdownWithin(folder, name string) error {
	folder, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return err
	}
	name, err = filepath.EvalSymlinks(name)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(folder, name)
	if err != nil || rel != "." && !filepath.IsLocal(rel) {
		return errors.New("outside the folder")
	}
	return nil
}
