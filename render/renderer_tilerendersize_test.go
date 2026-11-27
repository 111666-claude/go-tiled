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
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
	"testing/fstest"

	"github.com/lafriks/go-tiled"
)

var (
	trsRed  = color.NRGBA{0xff, 0x00, 0x00, 0xff}
	trsBlue = color.NRGBA{0x00, 0x00, 0xff, 0xff}
)

// encodePNG returns the PNG encoding of img.
func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// solidImage returns a w×h image filled with c. If split is true, the left
// half is filled with c2 instead (used to verify flips).
func solidImage(w, h int, c, c2 color.NRGBA, split bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if split && x < w/2 {
				img.SetNRGBA(x, y, c2)
			} else {
				img.SetNRGBA(x, y, c)
			}
		}
	}
	return img
}

// newTileRenderSizeRenderer builds a 1×1 map of 16×16 cells (or the given
// grid size) whose single layer contains tile ID 0 of ts, served from files.
func newTileRenderSizeRenderer(t *testing.T, ts *tiled.Tileset, orientation string, gridW, gridH int, files map[string][]byte) *Renderer {
	t.Helper()

	mapFS := fstest.MapFS{}
	for name, data := range files {
		mapFS[name] = &fstest.MapFile{Data: data}
	}

	m := &tiled.Map{
		Orientation: orientation,
		Width:       1,
		Height:      1,
		TileWidth:   gridW,
		TileHeight:  gridH,
		Tilesets:    []*tiled.Tileset{ts},
		Layers: []*tiled.Layer{{
			Visible: true,
			Opacity: 1,
			Tiles:   []*tiled.LayerTile{{Tileset: ts}},
		}},
	}

	renderer, err := NewRendererWithFileSystem(m, mapFS)
	if err != nil {
		t.Fatal(err)
	}
	return renderer
}

// atlasTileset returns a tileset backed by a single atlas image holding one
// tile of tileW×tileH pixels.
func atlasTileset(tileW, tileH int, img image.Image) *tiled.Tileset {
	return &tiled.Tileset{
		FirstGID:   1,
		TileWidth:  tileW,
		TileHeight: tileH,
		TileCount:  1,
		Columns:    1,
		Image:      &tiled.Image{Source: "atlas.png", Width: tileW, Height: tileH},
	}
}

// assertCell checks that every pixel inside rect is wantInside and every
// pixel of the 16×16 result outside rect is fully transparent.
func assertCell(t *testing.T, img *image.NRGBA, rect image.Rectangle, wantInside color.NRGBA) {
	t.Helper()
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			got := img.NRGBAAt(x, y)
			if image.Pt(x, y).In(rect) {
				if got != wantInside {
					t.Fatalf("pixel (%d,%d) = %v, want %v", x, y, got, wantInside)
				}
			} else if got.A != 0 {
				t.Fatalf("pixel (%d,%d) outside cell = %v, want transparent", x, y, got)
			}
		}
	}
}

// TestRenderer_TileRenderSizeGridStretch is the regression test for a tileset
// with tilerendersize="grid" fillmode="stretch": a 4×8 tile on a 16×16 grid
// must be stretched to cover the entire cell (previously it was drawn at its
// native 4×8 size, leaving the rest of the cell blank).
func TestRenderer_TileRenderSizeGridStretch(t *testing.T) {
	ts := atlasTileset(4, 8, solidImage(4, 8, trsRed, trsRed, false))
	ts.TileRenderSize = tiled.TileRenderSizeGrid
	ts.FillMode = tiled.FillModeStretch

	renderer := newTileRenderSizeRenderer(t, ts, "orthogonal", 16, 16, map[string][]byte{
		"atlas.png": encodePNG(t, solidImage(4, 8, trsRed, trsRed, false)),
	})

	if err := renderer.RenderLayer(0); err != nil {
		t.Fatal(err)
	}

	assertCell(t, renderer.Result, image.Rect(0, 0, 16, 16), trsRed)
}

// TestRenderer_TileRenderSizeGridPreserveAspectFit verifies that a 4×8 tile
// fitted into a 16×16 cell keeps its 1:2 aspect ratio (scaled to 8×16, not
// cropped) and is centered horizontally within the cell, as Tiled does.
func TestRenderer_TileRenderSizeGridPreserveAspectFit(t *testing.T) {
	tileImg := solidImage(4, 8, trsRed, trsRed, false)
	ts := atlasTileset(4, 8, tileImg)
	ts.TileRenderSize = tiled.TileRenderSizeGrid
	ts.FillMode = tiled.FillModePreserveAspectFit

	renderer := newTileRenderSizeRenderer(t, ts, "orthogonal", 16, 16, map[string][]byte{
		"atlas.png": encodePNG(t, tileImg),
	})

	if err := renderer.RenderLayer(0); err != nil {
		t.Fatal(err)
	}

	// 4×8 scaled by min(16/4, 16/8)=2 → 8×16, centered: columns 4..11.
	assertCell(t, renderer.Result, image.Rect(4, 0, 12, 16), trsRed)
}

// TestRenderer_TileRenderSizeTileDefault verifies that the default ("tile")
// render size keeps the native 4×8 image anchored to the bottom-left of the
// 16×16 cell, exactly as before tilerendersize support was added.
func TestRenderer_TileRenderSizeTileDefault(t *testing.T) {
	tileImg := solidImage(4, 8, trsRed, trsRed, false)
	ts := atlasTileset(4, 8, tileImg) // no TileRenderSize/FillMode set

	renderer := newTileRenderSizeRenderer(t, ts, "orthogonal", 16, 16, map[string][]byte{
		"atlas.png": encodePNG(t, tileImg),
	})

	if err := renderer.RenderLayer(0); err != nil {
		t.Fatal(err)
	}

	// Native 4×8, bottom-aligned: x 0..3, y 8..15.
	assertCell(t, renderer.Result, image.Rect(0, 8, 4, 16), trsRed)
}

// TestRenderer_TileRenderSizeGridImageCollection verifies grid/stretch for an
// image-collection tileset (one image file per tile, no atlas).
func TestRenderer_TileRenderSizeGridImageCollection(t *testing.T) {
	tileImg := solidImage(4, 8, trsRed, trsRed, false)
	ts := &tiled.Tileset{
		FirstGID:       1,
		TileWidth:      4,
		TileHeight:     8,
		TileCount:      1,
		TileRenderSize: tiled.TileRenderSizeGrid,
		FillMode:       tiled.FillModeStretch,
		Tiles: []*tiled.TilesetTile{{
			ID:    0,
			Image: &tiled.Image{Source: "tile.png", Width: 4, Height: 8},
		}},
	}

	renderer := newTileRenderSizeRenderer(t, ts, "orthogonal", 16, 16, map[string][]byte{
		"tile.png": encodePNG(t, tileImg),
	})

	if err := renderer.RenderLayer(0); err != nil {
		t.Fatal(err)
	}

	assertCell(t, renderer.Result, image.Rect(0, 0, 16, 16), trsRed)
}

// TestRenderer_TileRenderSizeGridFlipped verifies that flips are applied after
// grid scaling (matching Tiled), so a horizontally flipped stretched tile
// still covers the whole cell with its halves swapped.
func TestRenderer_TileRenderSizeGridFlipped(t *testing.T) {
	// Left half blue, right half red.
	tileImg := solidImage(4, 8, trsRed, trsBlue, true)
	ts := atlasTileset(4, 8, tileImg)
	ts.TileRenderSize = tiled.TileRenderSizeGrid
	ts.FillMode = tiled.FillModeStretch

	renderer := newTileRenderSizeRenderer(t, ts, "orthogonal", 16, 16, map[string][]byte{
		"atlas.png": encodePNG(t, tileImg),
	})
	renderer.m.Layers[0].Tiles[0].HorizontalFlip = true

	if err := renderer.RenderLayer(0); err != nil {
		t.Fatal(err)
	}

	// After the horizontal flip the left half is red, the right half blue,
	// and the whole 16×16 cell is covered.
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			want := trsRed
			if x >= 8 {
				want = trsBlue
			}
			if got := renderer.Result.NRGBAAt(x, y); got != want {
				t.Fatalf("pixel (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
}

// TestRenderer_TileRenderSizeGridIsometric verifies grid/stretch on an
// isometric map: the scaled tile keeps its correspondence to the diamond cell.
func TestRenderer_TileRenderSizeGridIsometric(t *testing.T) {
	tileImg := solidImage(4, 8, trsRed, trsRed, false)
	ts := atlasTileset(4, 8, tileImg)
	ts.TileRenderSize = tiled.TileRenderSizeGrid
	ts.FillMode = tiled.FillModeStretch

	renderer := newTileRenderSizeRenderer(t, ts, "isometric", 16, 16, map[string][]byte{
		"atlas.png": encodePNG(t, tileImg),
	})

	if err := renderer.RenderLayer(0); err != nil {
		t.Fatal(err)
	}

	// 1×1 isometric map: the single 16×16 cell is drawn at (0,0).
	assertCell(t, renderer.Result, image.Rect(0, 0, 16, 16), trsRed)
}

// TestRenderer_TileRenderSizeInvalid verifies that unknown render sizes, unknown
// fill modes and invalid dimensions produce explicit errors, and that a failed
// tile does not pollute the cache of other tiles.
func TestRenderer_TileRenderSizeInvalid(t *testing.T) {
	tileImg := solidImage(4, 8, trsRed, trsRed, false)
	pngData := encodePNG(t, tileImg)

	newAtlas := func() *tiled.Tileset {
		ts := atlasTileset(4, 8, tileImg)
		ts.TileRenderSize = tiled.TileRenderSizeGrid
		return ts
	}

	t.Run("unknown tile render size", func(t *testing.T) {
		ts := newAtlas()
		ts.TileRenderSize = "bogus"
		renderer := newTileRenderSizeRenderer(t, ts, "orthogonal", 16, 16, map[string][]byte{"atlas.png": pngData})
		if err := renderer.RenderLayer(0); !errors.Is(err, ErrUnsupportedTileRenderSize) {
			t.Fatalf("err = %v, want ErrUnsupportedTileRenderSize", err)
		}
	})

	t.Run("unknown fill mode", func(t *testing.T) {
		ts := newAtlas()
		ts.FillMode = "bogus"
		renderer := newTileRenderSizeRenderer(t, ts, "orthogonal", 16, 16, map[string][]byte{"atlas.png": pngData})
		if err := renderer.RenderLayer(0); !errors.Is(err, ErrUnsupportedFillMode) {
			t.Fatalf("err = %v, want ErrUnsupportedFillMode", err)
		}
	})

	t.Run("invalid grid size", func(t *testing.T) {
		ts := newAtlas()
		renderer := newTileRenderSizeRenderer(t, ts, "orthogonal", 0, 16, map[string][]byte{"atlas.png": pngData})
		if err := renderer.RenderLayer(0); !errors.Is(err, ErrInvalidTileSize) {
			t.Fatalf("err = %v, want ErrInvalidTileSize", err)
		}
	})

	t.Run("cache not polluted", func(t *testing.T) {
		bad := newAtlas()
		bad.FillMode = "bogus"

		good := atlasTileset(4, 8, tileImg)
		good.FirstGID = 2
		good.TileRenderSize = tiled.TileRenderSizeGrid
		good.FillMode = tiled.FillModeStretch
		good.Image = &tiled.Image{Source: "good.png", Width: 4, Height: 8}

		m := &tiled.Map{
			Orientation: "orthogonal",
			Width:       2,
			Height:      1,
			TileWidth:   16,
			TileHeight:  16,
			Tilesets:    []*tiled.Tileset{bad, good},
			Layers: []*tiled.Layer{{
				Visible: true,
				Opacity: 1,
				Tiles: []*tiled.LayerTile{
					{Tileset: bad},
					{Tileset: good},
				},
			}},
		}

		renderer, err := NewRendererWithFileSystem(m, fstest.MapFS{
			"atlas.png": &fstest.MapFile{Data: pngData},
			"good.png":  &fstest.MapFile{Data: pngData},
		})
		if err != nil {
			t.Fatal(err)
		}

		if err := renderer.RenderLayer(0); !errors.Is(err, ErrUnsupportedFillMode) {
			t.Fatalf("err = %v, want ErrUnsupportedFillMode", err)
		}

		// Fix the misconfiguration and render again: the good tileset's cached
		// entries must be intact and the layer must now render fully.
		bad.FillMode = tiled.FillModeStretch
		if err := renderer.RenderLayer(0); err != nil {
			t.Fatal(err)
		}
		assertCell(t, renderer.Result, image.Rect(0, 0, 32, 16), trsRed)
	})
}
