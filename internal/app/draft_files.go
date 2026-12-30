package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The files pasted into or dropped on a draft are held here and named in its
// Markdown by a stand-in address. They are uploaded when the draft is posted,
// so a draft given up leaves nothing on the server.

const (
	draftFilePrefix = "lazygit-upload/"
	// draftFileHeld is the largest file kept in memory, which may then go from
	// the disk, as a screenshot does. A larger one is read as it is posted.
	draftFileHeld = 10 << 20
	// slowestUpload is what a change with files allows a line, in bytes a second.
	slowestUpload = 64 << 10
)

var (
	draftFileAddress = regexp.MustCompile(draftFilePrefix + `[0-9a-f]{16}(?:\.[a-z0-9]{1,12})?`)
	plainExtension   = regexp.MustCompile(`^\.[a-z0-9]{1,12}$`)
	// shownPictures are the pictures a comment shows, here and on the servers.
	shownPictures = []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg"}
)

// draftFile is a file added to a draft: its data, or where to read them.
type draftFile struct {
	name    string
	size    int64
	picture bool
	data    []byte
	path    string
}

func (f draftFile) read() ([]byte, error) {
	if f.data != nil {
		return f.data, nil
	}
	file, err := os.Open(f.path)
	if err != nil {
		return nil, repository.UploadGone
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, repository.UploadLimit+1))
	if err == nil && len(data) > repository.UploadLimit {
		return nil, repository.UploadOver50MB
	}
	return data, err
}

type draftFileStore struct {
	mu    sync.Mutex
	files map[string]draftFile
}

// addedFile is a file as a draft names it. shown is what the editor draws of a
// picture, and nil for any other file, which is a link.
type addedFile struct {
	name, url string
	shown     *markdownPicture
}

func (f addedFile) image() mdeditor.Image {
	w, h := f.shown.width, f.shown.height
	if w > 480 {
		h, w = h*480/w, 480
	}
	return mdeditor.Image{Name: f.name, URL: f.url, Source: f.shown.source, Width: w, Height: h}
}

func (f addedFile) markdown() string {
	link := "[" + strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`).Replace(f.name) + "](" + f.url + ")"
	if f.shown != nil {
		return "!" + link
	}
	return link
}

// add keeps a file for a draft, unless the server would not take it.
func (d *draftFileStore) add(ctx context.Context, session hostingUploader, from mdeditor.ImageFile) (addedFile, error) {
	file := draftFile{name: filepath.Base(from.Name), size: int64(len(from.Data)), data: from.Data}
	if from.Data != nil {
		file.name = "image.png"
	} else {
		info, err := os.Stat(from.Path)
		if err != nil {
			return addedFile{}, repository.UploadGone
		}
		if !info.Mode().IsRegular() {
			return addedFile{}, repository.UploadNotAFile
		}
		file.name, file.size, file.path = filepath.Base(from.Path), info.Size(), from.Path
	}
	if session == nil {
		return addedFile{}, repository.UploadNoServer
	}
	if err := session.HostingAccepts(ctx, file.name, file.size); err != nil {
		return addedFile{}, err
	}
	extension := strings.ToLower(filepath.Ext(file.name))
	added := addedFile{name: file.name}
	if file.size <= draftFileHeld {
		data, err := file.read()
		if err != nil {
			return addedFile{}, err
		}
		file.data, file.path = data, ""
		if slices.Contains(shownPictures, extension) {
			picture, err := decodeMarkdownPicture(data)
			switch {
			case err == nil:
				file.picture, added.shown = true, &picture
				added.name = strings.TrimSuffix(file.name, filepath.Ext(file.name))
			case session.HostingUploads(ctx) == repository.UploadsMedia:
				return addedFile{}, repository.UploadNotAPicture
			}
		}
	}
	// The same picture has the same address, so it goes up once.
	var id [8]byte
	if file.picture {
		sum := sha256.Sum256(file.data)
		copy(id[:], sum[:])
	} else if _, err := rand.Read(id[:]); err != nil {
		return addedFile{}, err
	}
	if !plainExtension.MatchString(extension) {
		extension = ""
	}
	added.url = draftFilePrefix + hex.EncodeToString(id[:]) + extension
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.files == nil {
		d.files = map[string]draftFile{}
	}
	d.files[added.url] = file
	return added, nil
}

func (d *draftFileStore) get(address string) (draftFile, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	file, ok := d.files[address]
	return file, ok
}

// named lists the files texts name, each once.
func (d *draftFileStore) named(texts []string) []string {
	var addresses []string
	for _, text := range texts {
		for _, address := range draftFileAddress.FindAllString(text, -1) {
			if !slices.Contains(addresses, address) {
				addresses = append(addresses, address)
			}
		}
	}
	return addresses
}

// hostingUploader is the session that can upload a draft's files.
type hostingUploader interface {
	// HostingUploads says what can be added to a draft, without asking the server.
	HostingUploads(context.Context) repository.UploadKinds
	// HostingAccepts says why a file cannot be added, or nil.
	HostingAccepts(ctx context.Context, name string, size int64) error
	HostingUpload(ctx context.Context, name string, data []byte) (repository.HostedFile, error)
	// HostingAttaches says the server takes a file only onto what is already
	// posted, so the client adds it.
	HostingAttaches(context.Context) bool
}

// uploader is the open repository's session, or nil where it has no server.
func (a *app) uploader() hostingUploader {
	session, _ := a.session.(hostingUploader)
	return session
}

// uploadKindsState is what the open repository's server takes, as last read.
type uploadKindsState struct {
	key   uploadKindsKey
	kinds repository.UploadKinds
}

// uploadKindsKey is what the answer follows. It changes with every reading of
// the repository, as the branch and its remotes choose the server, and with
// the access given for it.
type uploadKindsKey struct {
	session hostingUploader
	branch  string
	remotes *repository.Remote
	access  int
}

// uploads says what can be added to a draft here. The session runs Git to tell,
// and bindings ask with every redraw, each step of a dragged divider among
// them. So this gives the last answer, and has a new one read in the
// background when what it follows has changed.
func (a *app) uploads() repository.UploadKinds {
	key := uploadKindsKey{session: a.uploader(), branch: a.snapshot.Branch, access: a.hostingAccessRevision}
	if len(a.snapshot.Remotes) > 0 {
		key.remotes = &a.snapshot.Remotes[0]
	}
	state := &a.uploadKinds
	if key == state.key {
		return state.kinds
	}
	// Until the new answer is in, the old one stands for the same repository:
	// the editor is not made again for each reading.
	if key.session != state.key.session {
		state.kinds = repository.UploadsNothing
	}
	state.key = key
	if key.session == nil {
		return state.kinds
	}
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		kinds := key.session.HostingUploads(ctx)
		a.updateChanged(func() bool {
			if key != a.uploadKinds.key || kinds == a.uploadKinds.kinds {
				return false
			}
			a.uploadKinds.kinds = kinds
			return true
		})
	}()
	return state.kinds
}

// notUploadedError is a file of a draft that did not reach the server.
type notUploadedError struct {
	name string
	err  error
}

func (e *notUploadedError) Error() string {
	return e.name + " was not uploaded, so nothing was posted. " + e.err.Error()
}

func (e *notUploadedError) Unwrap() error { return e.err }

// post sends a change under hostingWriteContext, with the files its texts name
// uploaded first and their addresses in the place of the stand-ins. Without all
// of them nothing is sent. It runs off the UI thread.
func (d *draftFileStore) post(page context.Context, session hostingUploader, send func(context.Context) error, texts ...*string) error {
	written := make([]string, len(texts))
	for i, text := range texts {
		written[i] = *text
	}
	addresses := d.named(written)
	files := map[string]draftFile{}
	var size int64
	for _, address := range addresses {
		file, ok := d.get(address)
		if !ok {
			return repository.UploadGone
		}
		files[address], size = file, size+file.size
	}
	ctx, cancel := hostingWriteContext(page, time.Duration(size/slowestUpload)*time.Second)
	defer cancel()
	if len(addresses) == 0 {
		return send(ctx)
	}
	if session == nil {
		return repository.UploadNoServer
	}
	attaches := session.HostingAttaches(ctx)
	attached := map[string]forge.File{}
	for _, address := range addresses {
		file := files[address]
		data, err := file.read()
		if err != nil {
			return &notUploadedError{file.name, err}
		}
		if attaches {
			attached[address] = forge.File{Name: file.name, Data: data}
			continue
		}
		stored, err := session.HostingUpload(ctx, file.name, data)
		if err != nil {
			if ctx.Err() != nil && !errors.Is(err, ctx.Err()) {
				err = ctx.Err()
			}
			return &notUploadedError{file.name, err}
		}
		for i := range written {
			written[i] = hostedText(written[i], address, stored)
		}
	}
	if attaches {
		ctx = forge.WithFiles(ctx, attached)
	}
	before := make([]string, len(texts))
	for i, text := range texts {
		before[i], *text = *text, written[i]
	}
	if err := send(ctx); err != nil {
		for i, text := range texts {
			*text = before[i]
		}
		return err
	}
	d.release(addresses)
	return nil
}

// hostedText puts an uploaded file's address in the place of its stand-in. A
// video whose link is alone in its line plays on the server's page.
func hostedText(text, address string, stored repository.HostedFile) string {
	if stored.Playing != "" {
		link := regexp.MustCompile(`(?m)^[ \t]*\[(?:\\.|[^\]\\\n])*\]\(` + regexp.QuoteMeta(address) + `\)[ \t]*$`)
		text = link.ReplaceAllLiteralString(text, stored.Playing)
	}
	return strings.ReplaceAll(text, address, stored.Address)
}

// release lets go of files that are posted. Pictures stay: the page shows them
// until it is read again.
func (d *draftFileStore) release(addresses []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, address := range addresses {
		if !d.files[address].picture {
			delete(d.files, address)
		}
	}
}

// addToDraft takes files into a draft and tells of those that cannot be added.
// It may ask the server, so it runs off the UI thread.
func (a *app) addToDraft(ctx context.Context, session hostingUploader, files []mdeditor.ImageFile) []addedFile {
	var added []addedFile
	refused := map[string][]string{}
	var reasons []error
	for _, file := range files {
		one, err := a.draftFiles.add(ctx, session, file)
		if ctx.Err() != nil {
			return nil
		}
		if err == nil {
			added = append(added, one)
			continue
		}
		if refused[err.Error()] == nil {
			reasons = append(reasons, err)
		}
		refused[err.Error()] = append(refused[err.Error()], file.Name)
	}
	if len(reasons) > 0 {
		a.update(func() {
			var lines []string
			for _, reason := range reasons {
				lines = append(lines, strings.Join(refused[reason.Error()], ", ")+": "+safeError(reason))
			}
			title := tr("The file was not added")
			if count := len(files) - len(added); count > 1 {
				title = trf("%d files were not added", count)
			}
			a.notifyTranslated("error", title, strings.Join(lines, "\n"))
		})
	}
	return added
}

// takeDraftFiles has a block editor take the files dropped on it, pasted into
// it or chosen for it.
func (a *app) takeDraftFiles(doc *mdeditor.Document, session hostingUploader, options *mdeditor.Options) {
	options.ImageStore = func(ctx context.Context, files []mdeditor.ImageFile, _ string) ([]mdeditor.Image, error) {
		var images []mdeditor.Image
		for _, file := range a.addToDraft(ctx, session, files) {
			if file.shown != nil {
				images = append(images, file.image())
				continue
			}
			// A picture in a format the app cannot draw, HEIC for one.
			a.update(func() { insertDraftFile(doc, file) })
		}
		return images, nil
	}
	options.FileStore = func(ctx context.Context, paths []string, _ string) ([]mdeditor.File, error) {
		var links []mdeditor.File
		for _, file := range a.addToDraft(ctx, session, filesAt(paths)) {
			links = append(links, mdeditor.File{Name: file.name, URL: file.url})
		}
		return links, nil
	}
	options.OnError = func(err error) { a.notify("error", "The file was not added", safeError(err)) }
}

func filesAt(paths []string) []mdeditor.ImageFile {
	files := make([]mdeditor.ImageFile, len(paths))
	for i, path := range paths {
		files[i] = mdeditor.ImageFile{Name: filepath.Base(path), Path: path}
	}
	return files
}

// insertDraftFile puts a file at the caret: a picture, or a link in a paragraph
// of its own.
func insertDraftFile(doc *mdeditor.Document, file addedFile) {
	if file.shown != nil {
		image := file.image()
		doc.Rich().InsertAttachment(&richtext.Attachment{Name: image.Name, URL: image.URL, Image: image.Source, Width: image.Width, Height: image.Height})
		return
	}
	anchor, caret := doc.Selection()
	from, to := min(anchor, caret), max(anchor, caret)
	at, before := from, ""
	if start, _ := doc.Text().ParagraphRange(from); from > start {
		at, before = from+1, "\n"
	}
	doc.Edit(func(e *richtext.Edit) {
		e.ReplaceString(from, to, before+"\n", richtext.Attributes{})
		e.FormatParagraphs(at, at, func(style *richtext.ParagraphStyle) { *style = richtext.ParagraphStyle{} })
		e.ReplaceString(at, at, file.name, richtext.Attributes{Link: file.url})
		after := at + len([]rune(file.name)) + 1
		e.Select(after, after)
	})
}
