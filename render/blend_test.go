/*
Copyright (c) 2026 Lauris Bukšis <lauris@nix.lv>

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
*/

package render

import (
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/lafriks/go-tiled"
)

// solidTile returns a tile referencing a cached solid-color tile image.
func solidTile(r *Renderer, ts *tiled.Tileset, id uint32, c color.NRGBA) *tiled.LayerTile {
	r.tileCache[ts.FirstGID+id] = image.NewUniform(c)
	return &tiled.LayerTile{ID: id, Tileset: ts}
}

// newBlendTestRenderer creates a 1x1 orthogonal map renderer whose tile cache
// is primed with a red (GID 1) and a blue (GID 2) solid tile.
func newBlendTestRenderer(t *testing.T) (*Renderer, *tiled.Tileset) {
	t.Helper()

	m := &tiled.Map{
		Orientation: "orthogonal",
		RenderOrder: "right-down",
		Width:       1,
		Height:      1,
		TileWidth:   8,
		TileHeight:  8,
	}
	r, err := NewRenderer(m)
	if err != nil {
		t.Fatal(err)
	}

	return r, &tiled.Tileset{FirstGID: 1}
}

func renderLayers(t *testing.T, r *Renderer, layers ...*tiled.Layer) color.NRGBA {
	t.Helper()

	r.m.Layers = layers
	if err := r.RenderVisibleLayers(); err != nil {
		t.Fatal(err)
	}

	return r.Result.NRGBAAt(0, 0)
}

func assertColor(t *testing.T, got color.NRGBA, want color.NRGBA) {
	t.Helper()

	const tolerance = 2
	diff := func(a, b uint8) uint8 {
		if a > b {
			return a - b
		}
		return b - a
	}
	if diff(got.R, want.R) > tolerance || diff(got.G, want.G) > tolerance ||
		diff(got.B, want.B) > tolerance || diff(got.A, want.A) > tolerance {
		t.Errorf("color = %v, want %v (±%d)", got, want, tolerance)
	}
}

func TestRenderer_BlendModes(t *testing.T) {
	red := color.NRGBA{R: 0xff, A: 0xff}
	blue := color.NRGBA{B: 0xff, A: 0xff}

	tests := []struct {
		name      string
		blendMode string
		want      color.NRGBA
	}{
		// No blend mode set: layer is drawn over as before, blue wins.
		{"default is normal", "", blue},
		{"normal", "normal", blue},
		// Opaque red backdrop with opaque blue multiply layer blends to black.
		{"multiply", "multiply", color.NRGBA{A: 0xff}},
		// Opaque red backdrop with opaque blue screen layer blends to magenta.
		{"screen", "screen", color.NRGBA{R: 0xff, B: 0xff, A: 0xff}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, ts := newBlendTestRenderer(t)
			base := &tiled.Layer{Name: "base", Opacity: 1, Visible: true,
				Tiles: []*tiled.LayerTile{solidTile(r, ts, 0, red)}}
			top := &tiled.Layer{Name: "top", Opacity: 1, Visible: true, BlendMode: tt.blendMode,
				Tiles: []*tiled.LayerTile{solidTile(r, ts, 1, blue)}}

			assertColor(t, renderLayers(t, r, base, top), tt.want)
		})
	}
}

func TestRenderer_BlendModeLayerOpacity(t *testing.T) {
	red := color.NRGBA{R: 0xff, A: 0xff}
	blue := color.NRGBA{B: 0xff, A: 0xff}

	tests := []struct {
		name      string
		blendMode string
		want      color.NRGBA
	}{
		// Half-opacity blue multiply over red: 0.5*black + 0.5*red.
		{"multiply", "multiply", color.NRGBA{R: 0x80, A: 0xff}},
		// Half-opacity blue screen over red: 0.5*magenta + 0.5*red.
		{"screen", "screen", color.NRGBA{R: 0xff, B: 0x80, A: 0xff}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, ts := newBlendTestRenderer(t)
			base := &tiled.Layer{Name: "base", Opacity: 1, Visible: true,
				Tiles: []*tiled.LayerTile{solidTile(r, ts, 0, red)}}
			top := &tiled.Layer{Name: "top", Opacity: 0.5, Visible: true, BlendMode: tt.blendMode,
				Tiles: []*tiled.LayerTile{solidTile(r, ts, 1, blue)}}

			assertColor(t, renderLayers(t, r, base, top), tt.want)
		})
	}
}

func TestRenderer_BlendModePixelAlpha(t *testing.T) {
	r, ts := newBlendTestRenderer(t)

	red := &tiled.Layer{Name: "base", Opacity: 1, Visible: true,
		Tiles: []*tiled.LayerTile{solidTile(r, ts, 0, color.NRGBA{R: 0xff, A: 0xff})}}
	// Semi-transparent blue tile (pixel alpha 0x80) on a full-opacity multiply layer.
	halfBlue := &tiled.Layer{Name: "top", Opacity: 1, Visible: true, BlendMode: "multiply",
		Tiles: []*tiled.LayerTile{solidTile(r, ts, 1, color.NRGBA{B: 0xff, A: 0x80})}}

	// 0.5*black + 0.5*red, alpha stays opaque over the opaque backdrop.
	assertColor(t, renderLayers(t, r, red, halfBlue), color.NRGBA{R: 0x80, A: 0xff})
}

func TestRenderer_BlendModeHiddenLayer(t *testing.T) {
	r, ts := newBlendTestRenderer(t)

	red := &tiled.Layer{Name: "base", Opacity: 1, Visible: true,
		Tiles: []*tiled.LayerTile{solidTile(r, ts, 0, color.NRGBA{R: 0xff, A: 0xff})}}
	hidden := &tiled.Layer{Name: "hidden", Opacity: 1, Visible: false, BlendMode: "multiply",
		Tiles: []*tiled.LayerTile{solidTile(r, ts, 1, color.NRGBA{B: 0xff, A: 0xff})}}

	// Hidden layers do not take part in compositing.
	assertColor(t, renderLayers(t, r, red, hidden), color.NRGBA{R: 0xff, A: 0xff})
}

func TestRenderer_UnsupportedBlendMode(t *testing.T) {
	r, ts := newBlendTestRenderer(t)

	layer := &tiled.Layer{Name: "top", Opacity: 1, Visible: true, BlendMode: "overlay",
		Tiles: []*tiled.LayerTile{solidTile(r, ts, 1, color.NRGBA{B: 0xff, A: 0xff})}}
	r.m.Layers = []*tiled.Layer{layer}

	err := r.RenderVisibleLayers()
	if !errors.Is(err, ErrUnsupportedBlendMode) {
		t.Errorf("err = %v, want %v", err, ErrUnsupportedBlendMode)
	}
}
