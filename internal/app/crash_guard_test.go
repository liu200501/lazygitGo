package app

import (
	"context"
	"encoding/binary"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/container"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
)

func TestMarkdownPictureRefusesHugeCanvas(t *testing.T) {
	// The header alone claims the most pixels a GIF can: 17 GB decoded.
	huge := []byte("GIF89a")
	huge = binary.LittleEndian.AppendUint16(huge, 65535)
	huge = binary.LittleEndian.AppendUint16(huge, 65535)
	huge = append(huge, 0, 0, 0, ';')
	if _, err := decodeMarkdownPicture(huge); !errors.Is(err, errMarkdownPicturePixels) {
		t.Fatalf("err = %v, want the pixel limit", err)
	}
	picture, err := decodeMarkdownPicture([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="30" height="20"><rect width="30" height="20"/></svg>`))
	if err != nil || picture.width != 30 || picture.height != 20 {
		t.Fatalf("an SVG gave %+v, %v", picture, err)
	}
}

// A fault while painting leaves out that drawing alone: what comes after it is
// painted, unclipped, and the fault is not met again in every frame.
func TestPaintFaultIsContained(t *testing.T) {
	calls, painted := 0, 0
	var faulty ui.Element
	tt := ui.NewTester(func() {
		faulty = ui.Box().Style(style.Width(20), style.Height(20)).Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
			calls++
			clipPaint(p, r, 0, func() { panic("paint boom") })
		}))
		ui.Box().Style(style.Width(100), style.Height(100)).Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
			painted++
			p.Fill(r, style.RGB(255, 0, 0), 0)
		}))
	}, 200, 200)
	t.Cleanup(tt.Close)
	tt.Frame()
	img := tt.Image()
	for range 3 {
		faulty.Repaint()
		tt.Frame()
	}
	if calls != 1 {
		t.Errorf("the faulty drawing ran %d times, want 1", calls)
	}
	if painted == 0 {
		t.Error("the next element was not painted")
	}
	red := false
	for i := 0; i+3 < len(img.Pix); i += 4 {
		red = red || img.Pix[i] > 200 && img.Pix[i+1] < 50 && img.Pix[i+2] < 50
	}
	if !red {
		t.Error("the fault's clip was left on: the next element does not show")
	}
}

func TestMenuFaultIsContained(t *testing.T) {
	a := newApp(fakeOpener{})
	previous := buttonSink
	buttonSink = a
	t.Cleanup(func() { buttonSink = previous })
	tt := ui.NewTester(func() {
		ui.Box().Label("Row").Style(style.Width(80), style.Height(40)).
			ObserveInput(a.rightClickChooses(func() { panic("choose boom") })).
			PopoverMenu(safeEvent(func(*ui.Menu) { panic("menu boom") }))
	}, 200, 200)
	t.Cleanup(tt.Close)
	tt.Frame()
	tt.RightClickAt(ui.Point{X: 10, Y: 10})
	tt.Frame()
	if a.crash == "" {
		t.Fatal("the fault was not recorded")
	}
}

func TestMarkdownOptionsContainFaults(t *testing.T) {
	a := newApp(fakeOpener{})
	previous := buttonSink
	buttonSink = a
	t.Cleanup(func() { buttonSink = previous })
	o := safeMarkdownOptions(mdeditor.Options{
		OnChange:      func() { panic("change boom") },
		OpenLocalLink: func(string) { panic("link boom") },
		ImageStore: func(context.Context, []mdeditor.ImageFile, string) ([]mdeditor.Image, error) {
			panic("store boom")
		},
	})
	o.OnChange()
	o.OpenLocalLink("x")
	if _, err := o.ImageStore(context.Background(), nil, ""); err == nil {
		t.Error("a store's fault was not reported as an error")
	}
	if o.FileStore != nil || o.OnError != nil || o.Media != nil {
		t.Error("callbacks that were not set must stay nil: they turn features on")
	}
}

func TestContainerFaultEndsTheWait(t *testing.T) {
	a := newApp(fakeOpener{})
	settled := make(chan struct{})
	a.updateChanged = func(fn func() bool) {
		fn()
		if a.ssh.containers.pending == 0 && a.ssh.containers.cancel == nil {
			close(settled)
		}
	}
	a.ssh.workspaceOpen = true
	a.ssh.containers.loading = true
	ctx, cancel := context.WithCancel(context.Background())
	a.ssh.containers.cancel = cancel
	a.loadAllContainers(ctx, cancel, a.ssh.containers.seq,
		func(context.Context) ([]container.Container, error) { panic("list boom") }, nil)
	select {
	case <-settled:
	case <-time.After(5 * time.Second):
		t.Fatal("the picker is still loading")
	}
	if a.ssh.containers.loading || a.ssh.containers.err == "" {
		t.Errorf("loading %v, err %q", a.ssh.containers.loading, a.ssh.containers.err)
	}
}

// No boundary takes a panic of these callbacks, so a bare function given to one
// can end the app. This names those that are not wrapped.
func TestPlatformCallbacksAreWrapped(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	watched := map[string]bool{
		"Draw": true, "DrawOver": true, "ObserveInput": true, "OnPaste": true, "OnFileDrop": true,
		"OnScroll": true, "PopoverMenu": true, "PopoverMenuButton": true, "AfterFrame": true,
	}
	files := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(files, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			method, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if from, ok := method.X.(*ast.Ident); ok && from.Name == "time" && method.Sel.Name == "AfterFunc" {
				t.Errorf("%s: use safeAfterFunc", files.Position(call.Pos()))
			}
			if !watched[method.Sel.Name] {
				return true
			}
			for _, argument := range call.Args {
				if _, bare := argument.(*ast.FuncLit); bare {
					t.Errorf("%s: %s takes a bare function; wrap it in safeEvent or safeDraw", files.Position(argument.Pos()), method.Sel.Name)
				}
			}
			return true
		})
	}
}
