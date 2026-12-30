package app

import (
	"hash/fnv"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// avatarPalette is the set of colors a generated author avatar picks from.
// They do not follow the theme, as GitHub's identicons do not, so a person
// keeps the same color whichever palette the window shows, and the white
// initial stays readable on every one of them.
var avatarPalette = []s.Color{
	s.Hex("#3b63d9"), // blue
	s.Hex("#6e4fe0"), // violet
	s.Hex("#b21fc2"), // magenta
	s.Hex("#cf3439"), // red
	s.Hex("#bd4f26"), // orange
	s.Hex("#9a5f17"), // amber
	s.Hex("#2c7c44"), // green
	s.Hex("#0e7a70"), // teal
	s.Hex("#2470ab"), // steel blue
	s.Hex("#bf3368"), // pink
	s.Hex("#5b6b84"), // slate
	s.Hex("#855e53"), // brown
}

// avatarTextColor is the initial's color; every palette color is dark enough
// for white, in either theme.
var avatarTextColor = s.RGB(255, 255, 255)

// authorAvatarBitmap returns the cached hosting photo for a commit. The
// caller owns the non-blocking cache lookup and supplies only its redraw hook,
// never a Context or Element, so painter and widget callers share one store.
func (a *app) authorAvatarBitmap(commit repository.Commit, invalidate func()) *ui.Bitmap {
	return a.authorPicture(commit, false, invalidate)
}

// authorPictureAt is the cached photo of a commit's author on the host at web,
// for a repository that is not the one open.
func (a *app) authorPictureAt(web string, commit repository.Commit, invalidate func()) *ui.Bitmap {
	if a.authorAvatars == nil || web == "" {
		return nil
	}
	if source, ok := avatarSourceFor(web, commit); ok {
		return a.authorAvatars.lookup(source, invalidate)
	}
	return nil
}

func (a *app) authorPicture(commit repository.Commit, large bool, invalidate func()) *ui.Bitmap {
	if a.authorAvatars == nil {
		return nil
	}
	remotes := a.snapshot.Remotes
	// Prefer origin; a fork's upstream must not override its configured host.
	for pass := 0; pass < 2; pass++ {
		found := false
		for _, remote := range remotes {
			if (remote.Name == "origin") != (pass == 0) {
				continue
			}
			if source, ok := avatarSourceFor(a.remoteWebAddress(remote), commit); ok {
				source.large = large
				bitmap := a.authorAvatars.lookup(source, invalidate)
				found = true
				if bitmap != nil {
					return bitmap
				}
				break
			}
		}
		if found {
			break
		}
	}
	return nil
}

// authorAvatar draws the commit author's photo, or initial while there is none
// yet; the photo takes its place as it arrives.
func (a *app) authorAvatar(commit repository.Commit, size float32) {
	a.authorAvatarSized(commit, func() float32 { return size })
}

// authorAvatarSized is authorAvatar at a size read as it is drawn, so one that
// comes from a setting follows the setting at once.
func (a *app) authorAvatarSized(commit repository.Commit, size func() float32) {
	redrawn := a.avatarRedraw()
	a.avatarFace(commit, size, func() *ui.Bitmap { return a.authorAvatarBitmap(commit, redrawn) })
}

// authorAvatarAt is authorAvatarSized for a commit of a repository that is not
// the open one, whose host address is web. It reads web as it is drawn, as the
// address arrives after the list does.
func (a *app) authorAvatarAt(web func() string, commit repository.Commit, size func() float32) {
	redrawn := a.avatarRedraw()
	a.avatarFace(commit, size, func() *ui.Bitmap { return a.authorPictureAt(web(), commit, redrawn) })
}

func (a *app) avatarFace(commit repository.Commit, size func() float32, bitmap func() *ui.Bitmap) {
	type face struct {
		bitmap *ui.Bitmap
		size   float32
	}
	ui.DynamicOn(live(func() face { return face{bitmap(), size()} }), func(f face) {
		drawAuthorAvatar(commit.AuthorName, commit.AuthorEmail, f.size, f.bitmap)
	})
}

func drawAuthorAvatar(name, email string, size float32, bitmap *ui.Bitmap) {
	initial := authorInitial(name, email)
	round := s.Of(s.Width(size), s.Height(size), s.Radius(size/2), s.Align(s.Center), s.Justify(s.Center),
		s.NoShrink(true), s.Overflow(s.Clip))
	if bitmap == nil && initial == "?" {
		// The native initials intentionally produce no glyph for punctuation.
		// Preserve our visible unknown-author fallback for that one case.
		ui.Row().Label(authorLabel(name, email)).Style(round, s.Background(avatarColor(name, email))).Children(func() {
			ui.Text("?").Style(s.FontWeight(s.Bold), s.FontSize(size*0.5), s.TextColor(avatarTextColor))
		})
		return
	}
	// Native Avatar owns the circular crop and photo path. Passing the
	// established initial/palette preserves lazygitGo's identity across themes
	// and its readable, single-letter presentation for ordinary authors.
	if bitmap != nil {
		// The native Avatar keeps its own radius and photo size, so any other
		// size turns the circle into a rounded square. A photo covers the whole
		// circle, so it also gets no palette fill, which would only show as a
		// colored fringe on the anti-aliased edge.
		ui.Row().Label(authorLabel(name, email)).Style(round).Children(func() {
			ui.Image(bitmap).Fit(ui.Cover).Style(s.Width(size), s.Height(size))
		})
		return
	}
	ui.Avatar(initial, nil).Label(authorLabel(name, email)).
		Style(s.Width(size), s.Height(size), s.Radius(size/2), s.Background(avatarColor(name, email)))
}

// authorInitial is the letter the avatar shows: the first letter of the
// author's first name, of the email's local part when the name says nothing,
// and "?" when neither does.
func authorInitial(name, email string) string {
	for _, field := range []string{name, email} {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		r, _ := utf8.DecodeRuneInString(field)
		if r == utf8.RuneError || (!unicode.IsLetter(r) && !unicode.IsDigit(r)) {
			continue
		}
		return string(unicode.ToUpper(r))
	}
	return "?"
}

// avatarColor is the avatar's color, chosen from the palette by a hash of the
// author's email, so the same person keeps it from one commit to the next and
// from one run to the next.
func avatarColor(name, email string) s.Color {
	seed := strings.ToLower(strings.TrimSpace(email))
	if seed == "" {
		seed = strings.ToLower(strings.TrimSpace(name))
	}
	if seed == "" {
		return avatarPalette[0]
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(seed))
	// FNV leaves strings that differ in one byte close together, so equal
	// authors would cluster on one color; the finalizer spreads them.
	h := hash.Sum32()
	h ^= h >> 16
	h *= 0x7feb352d
	h ^= h >> 15
	return avatarPalette[h%uint32(len(avatarPalette))]
}

// authorLabel is what assistive technology calls the avatar: the author's
// name, or the email when the name is empty.
func authorLabel(name, email string) string {
	if name = strings.TrimSpace(name); name != "" {
		return name
	}
	return strings.TrimSpace(email)
}

// urlAvatar draws the photo at rawURL, as a hosting site gives for a person.
func (a *app) urlAvatar(name, rawURL string, size func() float32) {
	var source avatarSource
	if parsed, err := url.Parse(rawURL); err == nil && parsed.Host != "" && a.authorAvatars != nil {
		origin := parsed.Scheme + "://" + strings.ToLower(parsed.Host)
		if direct := normalizeAvatarURL(origin, rawURL); direct != "" {
			source = avatarSource{origin: origin, direct: direct}
		}
	}
	redrawn := a.avatarRedraw()
	a.avatarFace(repository.Commit{AuthorName: name}, size, func() *ui.Bitmap {
		if source.direct == "" || a.authorAvatars == nil {
			return nil
		}
		return a.authorAvatars.lookup(source, redrawn)
	})
}

// avatarRedraw is what the avatar store calls, from a worker, as a photo shown
// by this view arrives.
func (a *app) avatarRedraw() func() {
	store, services := a.authorAvatars, currentServices()
	if store != nil {
		store.showing()
	}
	return func() {
		services.Post(func() {
			store.shown()
			redraw()
		})
	}
}
