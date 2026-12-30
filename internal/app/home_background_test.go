package app

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// forgetSharedHomeBackground empties the decoded-picture cache the tabs share, so
// a test that counts or blocks decodes sees its own.
func forgetSharedHomeBackground() {
	forgetHomePicture()
}

func writeHomeBackgroundPNG(t *testing.T, path string) []byte {
	t.Helper()
	forgetSharedHomeBackground()
	t.Cleanup(forgetSharedHomeBackground)
	img := image.NewNRGBA(image.Rect(0, 0, 640, 360))
	for y := 0; y < 360; y++ {
		for x := 0; x < 640; x++ {
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(35 + x*130/640), G: uint8(65 + y*120/360),
				B: uint8(150 + x*80/640), A: 255,
			})
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func backgroundSettingsTester(t *testing.T) (*app, *ui.Tester, *updates) {
	t.Helper()
	a := newApp(fakeOpener{})
	a.pathUserData = t.TempDir()
	updated := newUpdates()
	a.update = updated.update
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	a.openSettings()
	redraw()
	tt.Frame()
	return a, tt, updated
}

func TestHomeBackgroundPickerErrorIsNotATranslationKey(t *testing.T) {
	const payload = "native chooser supplied an arbitrary error"
	stubScopedTranslationCatalog(t, map[string]string{
		"Could not set Home background": "Translated background failure",
		payload:                         "must not be used",
	})
	originalChoose := chooseHomeBackgroundPath
	chooseHomeBackgroundPath = func(mygo.OpenDialogOptions) ([]string, error) {
		return nil, errors.New(payload)
	}
	t.Cleanup(func() { chooseHomeBackgroundPath = originalChoose })
	a := newApp(fakeOpener{})
	updates := newUpdates()
	a.update = updates.update
	a.browseHomeBackground("")
	updates.waitForUpdate(t)
	if len(a.pendingToasts) != 1 {
		t.Fatalf("picker error notifications = %#v", a.pendingToasts)
	}
	toast := a.pendingToasts[0]
	if toast.title != "Translated background failure" || toast.description != payload {
		t.Fatalf("picker error notification = %#v", toast)
	}
}

func TestHomeBackgroundErrorDescriptionTranslatesOnlyKnownValidation(t *testing.T) {
	const payload = "filesystem or decoder supplied an arbitrary error"
	known := []string{
		"Choose an image no larger than 10 MiB",
		"Choose a valid PNG, JPEG, GIF, WebP, or BMP image",
		"Choose an image with at most 40 million pixels",
	}
	catalog := map[string]string{payload: "must not be used"}
	for _, message := range known {
		catalog[message] = "Translated " + message
	}
	stubScopedTranslationCatalog(t, catalog)
	for _, message := range known {
		if got, want := homeBackgroundErrorDescription(errors.New(message)), "Translated "+message; got != want {
			t.Errorf("known validation description = %q, want %q", got, want)
		}
	}
	if got := homeBackgroundErrorDescription(errors.New(payload)); got != payload {
		t.Fatalf("external error description = %q, want raw payload", got)
	}
}

func TestHomeBackgroundUploadPreviewsAndPersists(t *testing.T) {
	a, tt, updated := backgroundSettingsTester(t)
	path := filepath.Join(t.TempDir(), "home.png")
	writeHomeBackgroundPNG(t, path)
	restore := chooseHomeBackgroundPath
	var opts mygo.OpenDialogOptions
	chooseHomeBackgroundPath = func(got mygo.OpenDialogOptions) ([]string, error) {
		opts = got
		return []string{path}, nil
	}
	t.Cleanup(func() { chooseHomeBackgroundPath = restore })

	if err := tt.Click("Choose image"); err != nil {
		t.Fatalf("choose a background: %v", err)
	}
	updated.waitForUpdate(t)
	redraw()
	tt.Frame()
	if a.settings.HomeBackgroundPath != path || a.settingsUI.homeBackgroundPath != path || a.settingsUI.homeBackground == nil {
		t.Fatalf("the picked image was not installed: setting=%q cache=%q bitmap=%v",
			a.settings.HomeBackgroundPath, a.settingsUI.homeBackgroundPath, a.settingsUI.homeBackground != nil)
	}
	if got := loadAppSettings(a.pathUserData).HomeBackgroundPath; got != path {
		t.Fatalf("the stored background is %q, want %q", got, path)
	}
	if _, ok := tt.Find("Home background preview"); !ok {
		t.Fatalf("the selected image has no preview: %q", tt.Texts())
	}
	if !slices.Contains(tt.Texts(), "Home background updated") {
		t.Fatalf("the upload showed no success notification: %q", tt.Texts())
	}
	if opts.Title != "Choose a Home background" || opts.Directory || opts.Multiple {
		t.Fatalf("the native dialog options are wrong: %+v", opts)
	}
	if len(opts.Filters) != 1 || !slices.Equal(opts.Filters[0].Extensions,
		[]string{"png", "jpg", "jpeg", "gif", "webp", "bmp"}) {
		t.Fatalf("the native dialog filters are wrong: %+v", opts.Filters)
	}

	// Close Settings and verify the same cached bitmap is visible on Home,
	// while the ordinary repository controls remain interactive.
	a.closeSettings()
	redraw()
	tt.Frame()
	if _, ok := tt.Find("Home background"); !ok {
		t.Fatalf("Home does not render the selected image: %q", tt.Texts())
	}
	if err := tt.Click("Folder path"); err != nil {
		t.Fatalf("the background intercepts the repository controls: %v", err)
	}
}

func TestHomeBackgroundOpacityControlPersistsAndChangesRendering(t *testing.T) {
	a, tt, _ := backgroundSettingsTester(t)
	path := filepath.Join(t.TempDir(), "home.png")
	writeHomeBackgroundPNG(t, path)
	bitmap, err := readHomeBackground(path)
	if err != nil {
		t.Fatal(err)
	}
	a.settings.HomeBackgroundPath = path
	a.settings.HomeBackgroundOpacity = 0.1
	a.settingsUI.homeBackgroundPath = path
	a.settingsUI.homeBackground = bitmap
	a.closeSettings()
	redraw()
	tt.Frame()
	before := append([]byte(nil), tt.Image().Pix...)

	a.settings.HomeBackgroundOpacity = 0.9
	redraw()
	tt.Frame()
	if bytes.Equal(before, tt.Image().Pix) {
		t.Fatal("changing opacity did not change the rendered Home image")
	}

	a.openSettings()
	redraw()
	tt.Frame()
	if !tt.HasText("Background opacity") {
		t.Fatalf("Settings does not offer opacity: %q", tt.Texts())
	}
	slider, ok := tt.Find("Home image opacity")
	if !ok {
		t.Fatal("opacity slider has no accessible label")
	}
	// The Appearance page is taller than the window, so the slider starts
	// clipped out of view; scroll it fully into view before clicking it.
	refresh := func() {
		redraw()
		tt.Frame()
	}
	scrollSettingIntoView(t, tt, refresh, "Home image opacity")
	slider, _ = tt.Find("Home image opacity")
	// In 1.0 the knob's middle travels across the track less one 20-DIP knob,
	// and the opacity range starts at 0.05 rather than zero.
	fraction := float32((0.75 - 0.05) / (1 - 0.05))
	tt.ClickAt(ui.Point{X: slider.X + 10 + (slider.W-20)*fraction, Y: slider.Y + slider.H/2})
	redraw()
	tt.Frame()
	redraw()
	tt.Frame()
	if got := a.settings.HomeBackgroundOpacity; got < 0.7 || got > 0.8 {
		t.Fatalf("slider set opacity to %v, want about 0.75", got)
	}
	if got := loadAppSettings(a.pathUserData).HomeBackgroundOpacity; got != a.settings.HomeBackgroundOpacity {
		t.Fatalf("stored opacity = %v, running opacity = %v", got, a.settings.HomeBackgroundOpacity)
	}
}

func TestHomeBackgroundCanBeDisabledWithoutRemovingImage(t *testing.T) {
	a, tt, updated := backgroundSettingsTester(t)
	path := filepath.Join(t.TempDir(), "home.png")
	writeHomeBackgroundPNG(t, path)
	bitmap, err := readHomeBackground(path)
	if err != nil {
		t.Fatal(err)
	}
	a.settings.HomeBackgroundPath = path
	a.settings.HomeBackgroundOpacity = 0.37
	a.settingsUI.homeBackgroundPath = path
	a.settingsUI.homeBackground = bitmap
	redraw()
	tt.Frame()

	if err := tt.Click("Show no image"); err != nil {
		t.Fatalf("disable the background: %v", err)
	}
	redraw()
	tt.Frame()
	redraw()
	tt.Frame()
	if !a.settings.HomeBackgroundDisabled {
		t.Fatal("the background toggle did not disable the image")
	}
	if a.settings.HomeBackgroundPath != path || a.settings.HomeBackgroundOpacity != 0.37 ||
		a.settingsUI.homeBackgroundPath != path || a.settingsUI.homeBackground != bitmap {
		t.Fatal("disabling the image discarded its path, opacity, or decoded bitmap")
	}
	stored := loadAppSettings(a.pathUserData)
	if !stored.HomeBackgroundDisabled || stored.HomeBackgroundPath != path || stored.HomeBackgroundOpacity != 0.37 {
		t.Fatalf("the disabled image was not stored intact: %+v", stored)
	}
	if _, ok := tt.Find("Home background preview"); !ok {
		t.Fatal("disabling the image removed its Settings preview")
	}
	a.closeSettings()
	redraw()
	tt.Frame()
	if _, ok := tt.Find("Home background"); ok {
		t.Fatal("Home still renders a disabled background")
	}
	if a.settingsUI.homeBackground != nil || sharedHomeBackground.bitmap != nil {
		t.Fatal("a disabled background stayed in memory")
	}

	a.openSettings()
	redraw()
	tt.Frame()
	updated.waitForUpdate(t)
	redraw()
	tt.Frame()
	if err := tt.Click("Show image 1"); err != nil {
		t.Fatalf("re-enable the background: %v", err)
	}
	redraw()
	tt.Frame()
	redraw()
	tt.Frame()
	a.closeSettings()
	redraw()
	tt.Frame()
	if a.settings.HomeBackgroundDisabled || loadAppSettings(a.pathUserData).HomeBackgroundDisabled {
		t.Fatal("the background did not stay re-enabled")
	}
	if _, ok := tt.Find("Home background"); !ok {
		t.Fatal("re-enabling did not restore the retained Home image")
	}
	if a.settingsUI.homeBackground == nil || a.settings.HomeBackgroundOpacity != 0.37 {
		t.Fatal("re-enabling did not restore the picture and opacity")
	}
}

func TestHomeBackgroundRejectsDisguisedNonImageAndKeepsPrevious(t *testing.T) {
	a, tt, updated := backgroundSettingsTester(t)
	oldPath := filepath.Join(t.TempDir(), "old.png")
	writeHomeBackgroundPNG(t, oldPath)
	oldBitmap, err := readHomeBackground(oldPath)
	if err != nil {
		t.Fatal(err)
	}
	a.settings.HomeBackgroundPath = oldPath
	a.settingsUI.homeBackgroundPath = oldPath
	a.settingsUI.homeBackground = oldBitmap
	invalid := filepath.Join(t.TempDir(), "not-really.png")
	if err := os.WriteFile(invalid, []byte("this is text with an image extension"), 0o644); err != nil {
		t.Fatal(err)
	}
	restore := chooseHomeBackgroundPath
	chooseHomeBackgroundPath = func(mygo.OpenDialogOptions) ([]string, error) {
		return []string{invalid}, nil
	}
	t.Cleanup(func() { chooseHomeBackgroundPath = restore })
	redraw()
	tt.Frame()

	if err := tt.Click("Choose image"); err != nil {
		t.Fatal(err)
	}
	updated.waitForUpdate(t)
	redraw()
	tt.Frame()
	if a.settings.HomeBackgroundPath != oldPath || a.settingsUI.homeBackgroundPath != oldPath || a.settingsUI.homeBackground != oldBitmap {
		t.Fatal("an invalid replacement discarded the previous valid background")
	}
	if !slices.Contains(tt.Texts(), "Could not set Home background") ||
		!slices.Contains(tt.Texts(), "Choose a valid PNG, JPEG, GIF, WebP, or BMP image") {
		t.Fatalf("the invalid image did not explain the failure: %q", tt.Texts())
	}
}

func TestReadHomeBackgroundEnforcesTheExactSizeLimit(t *testing.T) {
	dir := t.TempDir()
	exact := filepath.Join(dir, "exact.png")
	data := writeHomeBackgroundPNG(t, exact)
	if int64(len(data)) > maxHomeBackgroundSize {
		t.Fatal("the PNG fixture is unexpectedly too large")
	}
	exactData := make([]byte, maxHomeBackgroundSize)
	copy(exactData, data)
	if err := os.WriteFile(exact, exactData, 0o644); err != nil {
		t.Fatal(err)
	}
	if bitmap, err := readHomeBackground(exact); err != nil || bitmap == nil {
		t.Fatalf("an exactly-10-MiB valid image was rejected: bitmap=%v err=%v", bitmap != nil, err)
	}

	oversize := filepath.Join(dir, "oversize.png")
	if err := os.WriteFile(oversize, make([]byte, maxHomeBackgroundSize+1), 0o644); err != nil {
		t.Fatal(err)
	}
	restore := decodeHomeBackground
	decodes := 0
	decodeHomeBackground = func(data []byte) (*ui.Bitmap, error) {
		decodes++
		return decodeHomeBackgroundForTest(data)
	}
	t.Cleanup(func() { decodeHomeBackground = restore })
	if _, err := readHomeBackground(oversize); err == nil || err.Error() != "Choose an image no larger than 10 MiB" {
		t.Fatalf("an oversized file returned the wrong error: %v", err)
	}
	if decodes != 0 {
		t.Fatalf("the oversized file reached the decoder %d times", decodes)
	}
}

func TestReadHomeBackgroundRejectsHugeDimensionsBeforeDecoding(t *testing.T) {
	// Only a PNG header is needed: DecodeConfig reads the dimensions without
	// allocating the 50-million-pixel image the header describes.
	data := make([]byte, 33)
	copy(data, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	binary.BigEndian.PutUint32(data[8:12], 13)
	copy(data[12:16], "IHDR")
	binary.BigEndian.PutUint32(data[16:20], 10_000)
	binary.BigEndian.PutUint32(data[20:24], 5_000)
	data[24] = 8 // bit depth
	data[25] = 6 // RGBA
	binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
	path := filepath.Join(t.TempDir(), "huge.png")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	restore := decodeHomeBackground
	decodes := 0
	decodeHomeBackground = func(data []byte) (*ui.Bitmap, error) {
		decodes++
		return ui.DecodeBitmap(data)
	}
	t.Cleanup(func() { decodeHomeBackground = restore })
	if _, err := readHomeBackground(path); err == nil || err.Error() != "Choose an image with at most 40 million pixels" {
		t.Fatalf("a decompression bomb returned the wrong error: %v", err)
	}
	if decodes != 0 {
		t.Fatalf("the oversized image reached the pixel decoder %d times", decodes)
	}
}

// decodeHomeBackgroundForTest keeps a stub's delegate outside the mutable seam.
func decodeHomeBackgroundForTest(data []byte) (*ui.Bitmap, error) {
	return ui.DecodeBitmap(data)
}

func TestReadHomeBackgroundReportsMissingFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.png")
	if bitmap, err := readHomeBackground(path); err == nil || bitmap != nil || !os.IsNotExist(err) {
		t.Fatalf("a missing background returned bitmap=%v err=%v", bitmap != nil, err)
	}
}

func TestRemoveHomeBackgroundClearsPreviewRenderingAndStore(t *testing.T) {
	a, tt, _ := backgroundSettingsTester(t)
	path := filepath.Join(t.TempDir(), "home.png")
	writeHomeBackgroundPNG(t, path)
	bitmap, err := readHomeBackground(path)
	if err != nil {
		t.Fatal(err)
	}
	a.settings.HomeBackgroundPath = path
	a.settingsUI.homeBackgroundPath = path
	a.settingsUI.homeBackground = bitmap
	redraw()
	tt.Frame()
	if err := tt.Click("Remove image 1"); err != nil {
		t.Fatalf("remove the background: %v", err)
	}
	redraw()
	tt.Frame()
	if a.settings.HomeBackgroundPath != "" || a.settingsUI.homeBackground != nil || a.settingsUI.homeBackgroundPath != "" {
		t.Fatal("removal left background state behind")
	}
	if got := loadAppSettings(a.pathUserData).HomeBackgroundPath; got != "" {
		t.Fatalf("removal left the stored path %q", got)
	}
	if _, ok := tt.Find("Home background preview"); ok {
		t.Fatal("removal left the Settings preview visible")
	}
	a.closeSettings()
	redraw()
	tt.Frame()
	if _, ok := tt.Find("Home background"); ok {
		t.Fatal("removal left the Home image visible")
	}
}

func TestHomeImageTilesAreInOrder(t *testing.T) {
	a, tt, _ := backgroundSettingsTester(t)
	path := filepath.Join(t.TempDir(), "home.png")
	writeHomeBackgroundPNG(t, path)
	bitmap, err := readHomeBackground(path)
	if err != nil {
		t.Fatal(err)
	}
	a.settings.HomeBackgroundPath = path
	a.settingsUI.homeBackgroundPath = path
	a.settingsUI.homeBackground = bitmap
	redraw()
	tt.Frame()

	preview, found := tt.Find("Home background preview")
	if !found {
		t.Fatal("Home background preview is missing")
	}
	none, noneFound := tt.Find("Show no image")
	add, addFound := tt.Find("Choose image")
	if !noneFound || !addFound || none.X+none.W > preview.X || add.X < preview.X+preview.W {
		t.Fatalf("the tiles are out of order: none=%+v preview=%+v add=%+v", none, preview, add)
	}
}

func TestResetSettingsRemovesHomeBackground(t *testing.T) {
	a, tt, _ := backgroundSettingsTester(t)
	path := filepath.Join(t.TempDir(), "home.png")
	writeHomeBackgroundPNG(t, path)
	bitmap, err := readHomeBackground(path)
	if err != nil {
		t.Fatal(err)
	}
	a.settings.HomeBackgroundPath = path
	a.settingsUI.homeBackgroundPath = path
	a.settingsUI.homeBackground = bitmap
	redraw()
	tt.Frame()
	if err := tt.Click("Reset to defaults"); err != nil {
		t.Fatal(err)
	}
	a.acceptConfirm()
	redraw()
	tt.Frame()
	if a.settings.HomeBackgroundPath != "" || a.settingsUI.homeBackground != nil {
		t.Fatal("resetting Settings left the Home background behind")
	}
	if got := loadAppSettings(a.pathUserData).HomeBackgroundPath; got != "" {
		t.Fatalf("reset left the stored background %q", got)
	}
}

func TestHomeBackgroundLoadsOnceAndRemovalRejectsStaleRead(t *testing.T) {
	a := newApp(fakeOpener{})
	updated := newUpdates()
	a.update = updated.update
	path := filepath.Join(t.TempDir(), "home.png")
	writeHomeBackgroundPNG(t, path)
	a.settings.HomeBackgroundPath = path

	restore := decodeHomeBackground
	var mu sync.Mutex
	decodes := 0
	started := make(chan struct{})
	release := make(chan struct{})
	decodeHomeBackground = func(data []byte) (*ui.Bitmap, error) {
		mu.Lock()
		decodes++
		mu.Unlock()
		close(started)
		<-release
		return ui.DecodeBitmap(data)
	}
	t.Cleanup(func() { decodeHomeBackground = restore })
	a.syncHomeBackground()
	a.syncHomeBackground()
	<-started
	a.removeHomeImage(path)
	close(release)
	updated.waitForUpdate(t)
	a.syncHomeBackground()
	mu.Lock()
	got := decodes
	mu.Unlock()
	if got != 1 {
		t.Fatalf("repeated frames decoded the same file %d times", got)
	}
	if a.settingsUI.homeBackground != nil || a.settingsUI.homeBackgroundPath != "" {
		t.Fatal("a stale read restored the removed background")
	}

	// Restoring the setting after all stale work has finished loads it once.
	a.settings.HomeBackgroundPath = path
	decodeHomeBackground = ui.DecodeBitmap
	a.syncHomeBackground()
	updated.waitForUpdate(t)
	a.syncHomeBackground()
	if a.settingsUI.homeBackground == nil || a.settingsUI.homeBackgroundPath != path {
		t.Fatal("the current background did not load after the stale result was ignored")
	}
}

func TestShutdownRejectsAndRetriesHomeBackgroundLoad(t *testing.T) {
	a := newApp(fakeOpener{})
	updated := newUpdates()
	a.update = updated.update
	path := filepath.Join(t.TempDir(), "home.png")
	writeHomeBackgroundPNG(t, path)
	a.settings.HomeBackgroundPath = path

	restore := decodeHomeBackground
	var mu sync.Mutex
	decodes := 0
	started := make(chan struct{})
	release := make(chan struct{})
	decodeHomeBackground = func(data []byte) (*ui.Bitmap, error) {
		mu.Lock()
		decodes++
		call := decodes
		mu.Unlock()
		if call == 1 {
			close(started)
			<-release
		}
		return ui.DecodeBitmap(data)
	}
	t.Cleanup(func() { decodeHomeBackground = restore })
	a.syncHomeBackground()
	<-started
	a.shutdown()
	close(release)
	updated.waitForUpdate(t)
	if a.settingsUI.homeBackground != nil || a.settingsUI.homeBackgroundPath != "" || len(a.pendingToasts) != 0 {
		t.Fatal("a background load installed its result after shutdown")
	}

	// Closing a repository returns to Home in a standalone app, so the empty
	// pending marker must allow that still-live page to have the image again,
	// which is there without another read.
	a.syncHomeBackground()
	if a.settingsUI.homeBackground == nil || a.settingsUI.homeBackgroundPath != path {
		t.Fatal("Home could not retry its background load after shutdown")
	}
}

func TestShutdownRejectsAHomeBackgroundSelection(t *testing.T) {
	a := newApp(fakeOpener{})
	a.pathUserData = t.TempDir()
	updated := newUpdates()
	a.update = updated.update
	oldPath := filepath.Join(t.TempDir(), "old.png")
	newPath := filepath.Join(t.TempDir(), "new.png")
	writeHomeBackgroundPNG(t, oldPath)
	writeHomeBackgroundPNG(t, newPath)
	a.settings.HomeBackgroundPath = oldPath
	a.saveSettings()

	restoreChoice := chooseHomeBackgroundPath
	chooseHomeBackgroundPath = func(mygo.OpenDialogOptions) ([]string, error) {
		return []string{newPath}, nil
	}
	t.Cleanup(func() { chooseHomeBackgroundPath = restoreChoice })
	restoreDecode := decodeHomeBackground
	started := make(chan struct{})
	release := make(chan struct{})
	decodeHomeBackground = func(data []byte) (*ui.Bitmap, error) {
		close(started)
		<-release
		return ui.DecodeBitmap(data)
	}
	t.Cleanup(func() { decodeHomeBackground = restoreDecode })

	a.browseHomeBackground("")
	<-started
	a.shutdown()
	close(release)
	updated.waitForUpdate(t)
	if a.settings.HomeBackgroundPath != oldPath || a.settingsUI.homeBackgroundPath == newPath {
		t.Fatal("a completed file selection changed the background after shutdown")
	}
	if len(a.pendingToasts) != 0 {
		t.Fatal("a closed page announced its stale background selection")
	}
	if got := loadAppSettings(a.pathUserData).HomeBackgroundPath; got != oldPath {
		t.Fatalf("a stale selection replaced the stored background with %q", got)
	}
}

func TestResetSettingsRejectsAnInflightHomeBackgroundSelection(t *testing.T) {
	a, tt, updated := backgroundSettingsTester(t)
	path := filepath.Join(t.TempDir(), "new.png")
	writeHomeBackgroundPNG(t, path)
	restoreChoice := chooseHomeBackgroundPath
	chooseHomeBackgroundPath = func(mygo.OpenDialogOptions) ([]string, error) {
		return []string{path}, nil
	}
	t.Cleanup(func() { chooseHomeBackgroundPath = restoreChoice })
	restoreDecode := decodeHomeBackground
	started := make(chan struct{})
	release := make(chan struct{})
	decodeHomeBackground = func(data []byte) (*ui.Bitmap, error) {
		close(started)
		<-release
		return ui.DecodeBitmap(data)
	}
	t.Cleanup(func() { decodeHomeBackground = restoreDecode })

	a.browseHomeBackground("")
	<-started
	if err := tt.Click("Reset to defaults"); err != nil {
		t.Fatal(err)
	}
	a.acceptConfirm()
	close(release)
	updated.waitForUpdate(t)
	redraw()
	tt.Frame()
	if a.settings.HomeBackgroundPath != "" || a.settingsUI.homeBackground != nil || a.settingsUI.homeBackgroundPath != "" {
		t.Fatal("an in-flight selection restored a background after Settings was reset")
	}
	if got := loadAppSettings(a.pathUserData).HomeBackgroundPath; got != "" {
		t.Fatalf("an in-flight selection restored the stored background %q", got)
	}
}

func TestHomeBackgroundValidationDescriptionIsTranslated(t *testing.T) {
	previousLanguage := currentLanguage
	currentLanguage = "zh-Hans"
	t.Cleanup(func() { currentLanguage = previousLanguage })
	a, tt, updated := backgroundSettingsTester(t)
	a.settings.Language = "zh-Hans"
	currentLanguage = "zh-Hans"
	redraw()
	tt.Frame()
	invalid := filepath.Join(t.TempDir(), "invalid.png")
	if err := os.WriteFile(invalid, []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	restore := chooseHomeBackgroundPath
	chooseHomeBackgroundPath = func(mygo.OpenDialogOptions) ([]string, error) {
		return []string{invalid}, nil
	}
	t.Cleanup(func() { chooseHomeBackgroundPath = restore })

	if err := tt.Click("选择图片"); err != nil {
		t.Fatalf("choose an invalid background: %v", err)
	}
	updated.waitForUpdate(t)
	redraw()
	tt.Frame()
	for _, want := range []string{"无法设置主页背景", "请选择有效的 PNG、JPEG、GIF、WebP 或 BMP 图片"} {
		if !slices.Contains(tt.Texts(), want) {
			t.Fatalf("the translated validation message does not show %q: %q", want, tt.Texts())
		}
	}
}

// Every tab draws one decoded picture: a second tab loading the same file does
// not decode it again, and a photograph is kept at screen size, not full size.
func TestTheHomeBackgroundIsDecodedOnceForAllTabsAndShrunk(t *testing.T) {
	sharedHomeBackground.Lock()
	sharedHomeBackground.bitmap = nil
	sharedHomeBackground.Unlock()
	path := filepath.Join(t.TempDir(), "photo.png")
	big := image.NewRGBA(image.Rect(0, 0, 5000, 3000))
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, big); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	decodes := 0
	original := decodeHomeBackground
	decodeHomeBackground = func(data []byte) (*ui.Bitmap, error) {
		decodes++
		return original(data)
	}
	t.Cleanup(func() { decodeHomeBackground = original })

	first, err := readHomeBackground(path)
	if err != nil {
		t.Fatal(err)
	}
	second, err := readHomeBackground(path)
	if err != nil {
		t.Fatal(err)
	}
	if first != second || decodes != 1 {
		t.Fatalf("a second tab decoded its own copy: same=%v decodes=%d", first == second, decodes)
	}
	if w, h := first.Size(); max(w, h) > maxHomeBackgroundSide {
		t.Fatalf("the picture was kept at %dx%d, longer than %d", w, h, maxHomeBackgroundSide)
	}
}

func TestHomeImagesAreKeptAndSwitched(t *testing.T) {
	a, tt, updated := backgroundSettingsTester(t)
	dir := t.TempDir()
	var paths []string
	for i, tint := range []color.NRGBA{{R: 200, G: 80, B: 60, A: 255}, {R: 60, G: 160, B: 90, A: 255}, {R: 60, G: 90, B: 200, A: 255}, {R: 220, G: 190, B: 70, A: 255}} {
		path := filepath.Join(dir, string(rune('a'+i))+".png")
		writeHomeBackgroundPNG(t, path)
		img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
		for at := 0; at < len(img.Pix); at += 4 {
			img.Pix[at], img.Pix[at+1], img.Pix[at+2], img.Pix[at+3] = tint.R, tint.G, tint.B, 255
		}
		var data bytes.Buffer
		if err := png.Encode(&data, img); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	restore, picked := chooseHomeBackgroundPath, ""
	chooseHomeBackgroundPath = func(mygo.OpenDialogOptions) ([]string, error) { return []string{picked}, nil }
	t.Cleanup(func() { chooseHomeBackgroundPath = restore })
	settle := func(what string, done func() bool) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); ; {
			updated.flushPending()
			redraw()
			tt.Frame()
			if done() {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("no %s: %q %q", what, a.settings.HomeBackgroundPath, a.settings.HomeBackgroundPaths)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	pick := func(button, path string) {
		t.Helper()
		picked = path
		if err := tt.Click(button); err != nil {
			t.Fatal(err)
		}
		settle("picked image", func() bool { return a.settings.HomeBackgroundPath == path })
	}
	kept := func(want ...string) {
		t.Helper()
		saved := loadAppSettings(a.pathUserData)
		if got := homeImages(saved); !slices.Equal(got, want) || saved.HomeBackgroundPath != a.settings.HomeBackgroundPath {
			t.Fatalf("kept %q showing %q, want %q", got, saved.HomeBackgroundPath, want)
		}
	}
	for _, path := range paths[:3] {
		pick("Choose image", path)
	}
	kept(paths[:3]...)
	settle("small copies", func() bool {
		return !slices.ContainsFunc(paths[:3], func(path string) bool { return a.settingsUI.homeThumbs[path] == nil })
	})
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		if err := tt.Click("Show image 3"); err != nil {
			t.Fatal(err)
		}
		image, _ := tt.Find("Show image 2")
		tt.MoveTo(ui.Point{X: image.X + 20, Y: image.Y + image.H/2})
		tt.Frame()
		saveScreenshot(t, shots, "home-images", tt)
	}

	if err := tt.Click("Show image 1"); err != nil {
		t.Fatal(err)
	}
	settle("first image", func() bool { return a.settingsUI.homeBackgroundPath == paths[0] && a.settingsUI.homeBackground != nil })
	kept(paths[:3]...)

	if _, ok := tt.Find("Choose image"); ok {
		t.Fatal("a fourth image is offered")
	}
	// A replacement takes the place of its own image, and is shown.
	pick("Replace image 2", paths[3])
	kept(paths[0], paths[3], paths[2])
	// A new image turns the background on again.
	if err := tt.Click("Show no image"); err != nil {
		t.Fatal(err)
	}
	settle("no image", func() bool { return a.settings.HomeBackgroundDisabled })
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "home-images-none", tt)
	}
	pick("Replace image 2", paths[1])
	if a.settings.HomeBackgroundDisabled {
		t.Fatal("a picked image stays off")
	}
	pick("Replace image 2", paths[3])
	// Removing another leaves the shown one.
	if err := tt.Click("Remove image 3"); err != nil {
		t.Fatal(err)
	}
	settle("removal", func() bool { return len(homeImages(a.settings)) == 2 })
	if a.settings.HomeBackgroundPath != paths[3] {
		t.Fatalf("removing another image shows %q", a.settings.HomeBackgroundPath)
	}
	kept(paths[0], paths[3])
	// Removing the shown one shows its neighbour.
	if err := tt.Click("Remove image 2"); err != nil {
		t.Fatal(err)
	}
	settle("next image", func() bool { return a.settings.HomeBackgroundPath == paths[0] })
	kept(paths[0])
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		settle("the picture", func() bool { return a.settingsUI.homeBackground != nil })
		saveScreenshot(t, shots, "home-images-one", tt)
	}
	a.closeSettings()
	if a.settingsUI.homeThumbs != nil {
		t.Fatal("closing Settings keeps the small copies")
	}
}
