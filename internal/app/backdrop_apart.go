package app

import (
	"image"
	"image/draw"

	"github.com/egoist/mygo/ui"
)

// A window draws shapes from masks that it keeps in one bitmap of at most 4096 by 4096
// pixels. Where they do not fit, the UI toolkit draws the shapes of a run, which are
// those with nothing else between them, in a layer as large as what is drawn on, and a
// canvas keeps the layers of all its runs. The medieval country kept 700 MB in this way.
//
// So pictures of many shapes are drawn away from the window instead, part by part, and
// none in parts that would take many layers. What is left is the picture alone.

const (
	// apartSide is how large the parts are at first, and apartLeast at least, in pixels.
	apartSide, apartLeast = 512, 64
	// apartMasks is how many pixels of masks surely fit, with what else the window
	// has there.
	apartMasks = 4 << 20
	// apartLayers is how much memory layers may take, in bytes, and apartLayer how much
	// each does for a pixel: it is there once to draw on and once to show.
	apartLayers, apartLayer = 64 << 20, 8
)

// apartParts are the parts of a picture.
func apartParts(w, h int) (parts []image.Rectangle) {
	for y := 0; y < h; y += apartSide {
		for x := 0; x < w; x += apartSide {
			parts = append(parts, image.Rect(x, y, min(x+apartSide, w), min(y+apartSide, h)))
		}
	}
	return parts
}

func drawPart(whole *image.RGBA, part image.Rectangle, paint func(p *ui.Painter, left, top float32, part ui.Rect)) error {
	fault := ""
	drawn := ui.RenderDrawTransparent(part.Dx(), part.Dy(), 1, func(p *ui.Painter, r ui.Rect) {
		defer keepEffectFault(&fault)
		paint(p, -float32(part.Min.X), -float32(part.Min.Y), r)
	})
	if fault != "" {
		return &effectError{text: fault}
	}
	draw.Draw(whole, part, drawn, image.Point{}, draw.Src)
	return nil
}

// layers is how much memory the shapes among ops may take in layers, in bytes, when
// they are drawn scale as large on w by h pixels.
func (l *scriptList) layers(ops []scriptOp, scale, w, h float64) float64 {
	masks, runs, open := 0.0, 0.0, false
	for i := range ops {
		op := &ops[i]
		if op.kind != opFill && op.kind != opFillDown {
			open = false
			continue
		}
		masks += min(float64(op.at.W)*scale+2, 4095) * min(float64(op.at.H)*scale+2, 4095)
		if masks > apartMasks && !open {
			runs, open = runs+1, true
		}
	}
	return runs * w * h * apartLayer
}

// scriptPart is a part of a picture, with what of the list shows in it.
type scriptPart struct {
	at  image.Rectangle
	ops []scriptOp
}

// parts divides a picture until each part of it takes little memory to draw.
func (l *scriptList) parts(ops []scriptOp) ([]scriptPart, error) {
	var parts []scriptPart
	var divide func(at image.Rectangle, ops []scriptOp) error
	divide = func(at image.Rectangle, ops []scriptOp) error {
		see := scriptLook{see: ui.Rect{X: float32(at.Min.X) - 1, Y: float32(at.Min.Y) - 1, W: float32(at.Dx()) + 2, H: float32(at.Dy()) + 2}}
		var shown []scriptOp
		for _, op := range ops {
			if see.shows(op.at) {
				shown = append(shown, op)
			}
		}
		if len(shown) == 0 {
			return nil
		}
		if l.layers(shown, 1, float64(at.Dx()), float64(at.Dy())) <= apartLayers {
			parts = append(parts, scriptPart{at, shown})
			return nil
		}
		if at.Dx() <= apartLeast && at.Dy() <= apartLeast {
			return &effectError{text: tr(scriptTooMuch)}
		}
		x, y := at.Min.X+(at.Dx()+1)/2, at.Min.Y+(at.Dy()+1)/2
		for _, part := range []image.Rectangle{{Min: at.Min, Max: image.Pt(x, y)}, {Min: image.Pt(x, at.Min.Y), Max: image.Pt(at.Max.X, y)},
			{Min: image.Pt(at.Min.X, y), Max: image.Pt(x, at.Max.Y)}, {Min: image.Pt(x, y), Max: at.Max}} {
			if !part.Empty() {
				if err := divide(part, shown); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, at := range apartParts(int(l.w), int(l.h)) {
		if err := divide(at, ops); err != nil {
			return nil, err
		}
	}
	return parts, nil
}

// stretches divides what a picture is made of into stretches: those of shapes can be
// drawn away from the window. What needs the GPU, or another picture, is between them.
func (l *scriptList) stretches() (all [][]scriptOp, shapes []bool) {
	from, some := 0, false
	end := func(to int) {
		if to > from {
			all, shapes = append(all, l.ops[from:to]), append(shapes, some)
		}
		from, some = to, false
	}
	for i := range l.ops {
		switch l.ops[i].kind {
		case opDraw, opShade, opShadeMany:
			end(i)
			from = i
			end(i + 1)
		case opFill, opFillDown:
			some = true
		}
	}
	end(len(l.ops))
	return all, shapes
}

// checkMemory reports whether the picture can be painted in little memory. room is how
// many pixels there still are for what is drawn away from the window.
func (l *scriptList) checkMemory(room *int) error {
	all, shapes := l.stretches()
	for i, ops := range all {
		if !shapes[i] {
			continue
		}
		if *room -= int(l.w) * int(l.h); *room < 0 {
			return &effectError{text: tr(scriptTooMuch)}
		}
		if _, err := l.parts(ops); err != nil {
			return err
		}
	}
	return nil
}

// apart draws the shapes of a picture. What comes back takes little to paint; it is one
// bitmap where nothing else is in the picture.
func (l *scriptList) apart(room *int) (*scriptList, *ui.Bitmap, error) {
	if err := l.checkMemory(room); err != nil {
		return nil, nil, err
	}
	all, shapes := l.stretches()
	light := &scriptList{w: l.w, h: l.h, points: l.points}
	for i, ops := range all {
		if !shapes[i] {
			light.ops = append(light.ops, ops...)
			continue
		}
		parts, err := l.parts(ops)
		if err != nil {
			return nil, nil, err
		}
		whole := image.NewRGBA(image.Rect(0, 0, int(l.w), int(l.h)))
		for _, part := range parts {
			of := scriptList{ops: part.ops, points: l.points}
			if err := drawPart(whole, part.at, func(p *ui.Painter, left, top float32, part ui.Rect) {
				of.draw(p, scriptLook{x: left, y: top, scale: 1, strength: 1, see: part})
			}); err != nil {
				return nil, nil, err
			}
		}
		bitmap := ui.NewBitmap(whole)
		if len(all) == 1 {
			return nil, bitmap, nil
		}
		light.ops = append(light.ops, scriptOp{kind: opBitmap, at: ui.Rect{W: l.w, H: l.h}, more: &scriptMore{bitmap: bitmap}})
	}
	light.points = nil // all shapes are drawn
	return light, nil, nil
}
