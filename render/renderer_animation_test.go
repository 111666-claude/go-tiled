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
	"image"
	"image/color"
	"image/png"
	"testing"
	"testing/fstest"
	"time"

	"github.com/lafriks/go-tiled"
)

var (
	animRed  = color.NRGBA{0xff, 0x00, 0x00, 0xff}
	animBlue = color.NRGBA{0x00, 0x00, 0xff, 0xff}
	animGray = color.NRGBA{0x80, 0x80, 0x80, 0xff}
)

// animAtlasPNG builds a 3×1 atlas (three 1×1 tiles: red, blue, gray) encoded as
// a PNG, suitable for fstest.MapFS.
func animAtlasPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	img.SetNRGBA(0, 0, animRed)
	img.SetNRGBA(1, 0, animBlue)
	img.SetNRGBA(2, 0, animGray)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// animTileset returns a 1×1-tile tileset whose tile 0 animates red (100ms)
// then blue (200ms), and whose tile 2 is static gray. Tile 0's own image is
// red, so a static render of tile 0 is distinguishable from its animation only
// by the second frame.
func animTileset() *tiled.Tileset {
	return &tiled.Tileset{
		FirstGID:   1,
		TileWidth:  1,
		TileHeight: 1,
		TileCount:  3,
		Columns:    3,
		Image:      &tiled.Image{Source: "atlas.png", Width: 3, Height: 1},
		Tiles: []*tiled.TilesetTile{{
			ID: 0,
			Animation: []*tiled.AnimationFrame{
				{TileID: 0, Duration: 100}, // red
				{TileID: 1, Duration: 200}, // blue
			},
		}},
	}
}

// newAnimRenderer builds a map whose single visible layer contains the given
// layer tiles, served from an in-memory filesystem.
func newAnimRenderer(t *testing.T, tiles []*tiled.LayerTile) *Renderer {
	t.Helper()

	m := &tiled.Map{
		Orientation: "orthogonal",
		Width:       len(tiles),
		Height:      1,
		TileWidth:   1,
		TileHeight:  1,
		RenderOrder: "right-down",
	}
	ts := animTileset()
	m.Tilesets = []*tiled.Tileset{ts}

	for i, tile := range tiles {
		if tile.Tileset == nil {
			tiles[i].Tileset = ts
		}
	}
	m.Layers = []*tiled.Layer{{
		Visible: true,
		Opacity: 1,
		Tiles:   tiles,
	}}

	mapFS := fstest.MapFS{"atlas.png": &fstest.MapFile{Data: animAtlasPNG(t)}}

	r, err := NewRendererWithFileSystem(m, mapFS)
	if err != nil {
		t.Fatal(err)
	}
	if r.engine == nil {
		t.Fatal("no renderer engine")
	}
	return r
}

// pixelAt returns the color of the single-pixel-tile cell at column x.
func pixelAt(r *Renderer, x int) color.NRGBA {
	return r.Result.NRGBAAt(x, 0)
}

func TestRenderer_RenderLayerAt_SelectsFrameByTime(t *testing.T) {
	// Two cells referencing the same animated tile must show the same frame.
	r := newAnimRenderer(t, []*tiled.LayerTile{
		{ID: 0},
		{ID: 0},
		{ID: 2}, // static tile
	})

	cases := []struct {
		name    string
		elapsed time.Duration
		want    [3]color.NRGBA
	}{
		{"0ms red", 0, [3]color.NRGBA{animRed, animRed, animGray}},
		{"99ms still red", 99 * time.Millisecond, [3]color.NRGBA{animRed, animRed, animGray}},
		{"100ms boundary switches to blue", 100 * time.Millisecond, [3]color.NRGBA{animBlue, animBlue, animGray}},
		{"150ms blue", 150 * time.Millisecond, [3]color.NRGBA{animBlue, animBlue, animGray}},
		{"300ms wraps back to red", 300 * time.Millisecond, [3]color.NRGBA{animRed, animRed, animGray}},
		{"450ms blue again", 450 * time.Millisecond, [3]color.NRGBA{animBlue, animBlue, animGray}},
	}

	for _, c := range cases {
		r.Clear()
		if err := r.RenderLayerAt(0, c.elapsed); err != nil {
			t.Fatal(err)
		}
		for x, want := range c.want {
			if got := pixelAt(r, x); got != want {
				t.Errorf("%s: cell %d = %v, want %v", c.name, x, got, want)
			}
		}
	}
}

// TestRenderer_RenderLayerAt_FlipsPreserved verifies that the animation frame
// image is rotated/flipped by the layer cell's flags, not by replacing them.
func TestRenderer_RenderLayerAt_FlipsPreserved(t *testing.T) {
	// Build a 2×1 atlas where tile 0 is left-half red / right-half blue (so a
	// horizontal flip is observable) and tile 1 is left-half blue / right-half
	// red. The animation of tile 0 shows tile 1 after 100ms.
	ts := &tiled.Tileset{
		FirstGID:   1,
		TileWidth:  2,
		TileHeight: 1,
		TileCount:  2,
		Columns:    2,
		Image:      &tiled.Image{Source: "split.png", Width: 4, Height: 1},
		Tiles: []*tiled.TilesetTile{{
			ID: 0,
			Animation: []*tiled.AnimationFrame{
				{TileID: 0, Duration: 100},
				{TileID: 1, Duration: 100},
			},
		}},
	}

	img := image.NewNRGBA(image.Rect(0, 0, 4, 1))
	img.SetNRGBA(0, 0, animRed)  // tile 0 left
	img.SetNRGBA(1, 0, animBlue) // tile 0 right
	img.SetNRGBA(2, 0, animBlue) // tile 1 left
	img.SetNRGBA(3, 0, animRed)  // tile 1 right
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}

	m := &tiled.Map{
		Orientation: "orthogonal", Width: 1, Height: 1,
		TileWidth: 2, TileHeight: 1, RenderOrder: "right-down",
		Tilesets: []*tiled.Tileset{ts},
		Layers: []*tiled.Layer{{
			Visible: true, Opacity: 1,
			Tiles: []*tiled.LayerTile{{ID: 0, Tileset: ts, HorizontalFlip: true}},
		}},
	}

	r, err := NewRendererWithFileSystem(m, fstest.MapFS{"split.png": &fstest.MapFile{Data: buf.Bytes()}})
	if err != nil {
		t.Fatal(err)
	}

	// At 0ms the shown image is tile 0 (left red, right blue), flipped -> left
	// blue, right red.
	r.Clear()
	if err := r.RenderLayerAt(0, 0); err != nil {
		t.Fatal(err)
	}
	if got := r.Result.NRGBAAt(0, 0); got != animBlue {
		t.Errorf("flipped tile 0 left pixel = %v, want blue", got)
	}
	if got := r.Result.NRGBAAt(1, 0); got != animRed {
		t.Errorf("flipped tile 0 right pixel = %v, want red", got)
	}

	// At 100ms the shown image is tile 1 (left blue, right red), flipped ->
	// left red, right blue.
	r.Clear()
	if err := r.RenderLayerAt(0, 100*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if got := r.Result.NRGBAAt(0, 0); got != animRed {
		t.Errorf("flipped animated frame left pixel = %v, want red", got)
	}
	if got := r.Result.NRGBAAt(1, 0); got != animBlue {
		t.Errorf("flipped animated frame right pixel = %v, want blue", got)
	}
}

// TestRenderer_RenderLayer_StaticIgnoresAnimation ensures the existing,
// time-less API keeps drawing the animated tile's own image, exactly as before
// (the tile's own image, not a sampled animation frame).
func TestRenderer_RenderLayer_StaticIgnoresAnimation(t *testing.T) {
	r := newAnimRenderer(t, []*tiled.LayerTile{{ID: 0}, {ID: 0}})

	if err := r.RenderLayer(0); err != nil {
		t.Fatal(err)
	}

	for x := 0; x < 2; x++ {
		if got := pixelAt(r, x); got != animRed {
			t.Errorf("static render cell %d = %v, want tile's own red image", x, got)
		}
	}
}

func TestRenderer_RenderVisibleLayersAt(t *testing.T) {
	r := newAnimRenderer(t, []*tiled.LayerTile{{ID: 0}, {ID: 0}, {ID: 2}})

	if err := r.RenderVisibleLayersAt(150 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if got := pixelAt(r, 0); got != animBlue {
		t.Errorf("cell 0 = %v, want blue at 150ms", got)
	}
	if got := pixelAt(r, 2); got != animGray {
		t.Errorf("static cell = %v, want gray", got)
	}
}

func TestRenderer_RenderLayerAt_OutOfBounds(t *testing.T) {
	r := newAnimRenderer(t, []*tiled.LayerTile{{ID: 0}})
	if err := r.RenderLayerAt(5, 0); err != ErrOutOfBounds {
		t.Errorf("RenderLayerAt out of bounds error = %v, want %v", err, ErrOutOfBounds)
	}
}

// TestRenderer_RenderLayerAt_HugeAndZeroDuration makes sure a pathological
// animation (zero-duration frames, a frame pointing at a missing tile) and a
// huge elapsed time terminate and produce an in-range image.
func TestRenderer_RenderLayerAt_HugeAndZeroDuration(t *testing.T) {
	r := newAnimRenderer(t, []*tiled.LayerTile{{ID: 0}})
	ts := r.m.Tilesets[0]
	ts.Tiles[0].Animation = []*tiled.AnimationFrame{
		{TileID: 1, Duration: 0},
		{TileID: 99, Duration: 50}, // missing tile: skipped
		{TileID: 2, Duration: 100},
	}

	r.Clear()
	if err := r.RenderLayerAt(0, time.Duration(1<<63-1)); err != nil {
		t.Fatal(err)
	}
	if got := pixelAt(r, 0); got != animGray {
		t.Errorf("huge time cell = %v, want gray (last usable frame)", got)
	}
}

// TestRenderer_RenderObjectGroupAt_AnimatedTileObject verifies tile objects
// (objects with a GID) animate on the same timeline as tile layers.
func TestRenderer_RenderObjectGroupAt_AnimatedTileObject(t *testing.T) {
	ts := animTileset()
	m := &tiled.Map{
		Orientation: "orthogonal", Width: 1, Height: 1,
		TileWidth: 1, TileHeight: 1, RenderOrder: "right-down",
		Tilesets: []*tiled.Tileset{ts},
		ObjectGroups: []*tiled.ObjectGroup{{
			Visible: true, Opacity: 1,
			Objects: []*tiled.Object{{
				ID: 1, GID: ts.FirstGID, // tile 0, the animated tile
				X: 0, Y: 0, Width: 1, Height: 1, Visible: true,
			}},
		}},
	}

	r, err := NewRendererWithFileSystem(m, fstest.MapFS{
		"atlas.png": &fstest.MapFile{Data: animAtlasPNG(t)},
	})
	if err != nil {
		t.Fatal(err)
	}

	r.Clear()
	if err := r.RenderObjectGroupAt(0, 0); err != nil {
		t.Fatal(err)
	}
	if got := r.Result.NRGBAAt(0, 0); got != animRed {
		t.Errorf("tile object at 0ms = %v, want red", got)
	}

	r.Clear()
	if err := r.RenderObjectGroupAt(0, 150*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if got := r.Result.NRGBAAt(0, 0); got != animBlue {
		t.Errorf("tile object at 150ms = %v, want blue", got)
	}
}

// TestRenderer_RenderVisibleLayersAt_FromTMX loads a real TMX document through
// the map loader (exercising the <animation>/<frame> XML decoding) and renders
// two cells that share one animated tile at different times.
func TestRenderer_RenderVisibleLayersAt_FromTMX(t *testing.T) {
	const tmx = `<?xml version="1.0" encoding="UTF-8"?>
<map version="1.10" tiledversion="1.10.2" orientation="orthogonal" renderorder="right-down" width="2" height="1" tilewidth="1" tileheight="1" infinite="0">
 <tileset firstgid="1" name="anim" tilewidth="1" tileheight="1" tilecount="3" columns="3">
  <image source="atlas.png" width="3" height="1"/>
  <tile id="0">
   <animation>
    <frame tileid="0" duration="100"/>
    <frame tileid="1" duration="200"/>
   </animation>
  </tile>
 </tileset>
 <layer id="1" name="Tiles" width="2" height="1">
  <data encoding="csv">
1,1
</data>
 </layer>
</map>`

	mapFS := fstest.MapFS{
		"map.tmx":   &fstest.MapFile{Data: []byte(tmx)},
		"atlas.png": &fstest.MapFile{Data: animAtlasPNG(t)},
	}

	m, err := tiled.LoadReader(".", bytes.NewReader([]byte(tmx)), tiled.WithFileSystem(mapFS))
	if err != nil {
		t.Fatal(err)
	}

	r, err := NewRendererWithFileSystem(m, mapFS)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		elapsed time.Duration
		want    color.NRGBA
	}{
		{0, animRed},
		{150 * time.Millisecond, animBlue},
		{300 * time.Millisecond, animRed},
	}
	for _, c := range cases {
		r.Clear()
		if err := r.RenderVisibleLayersAt(c.elapsed); err != nil {
			t.Fatal(err)
		}
		for x := 0; x < 2; x++ {
			if got := r.Result.NRGBAAt(x, 0); got != c.want {
				t.Errorf("elapsed %v cell %d = %v, want %v", c.elapsed, x, got, c.want)
			}
		}
	}

	// The original, time-less entry point keeps drawing the tile's own image.
	r.Clear()
	if err := r.RenderVisibleLayers(); err != nil {
		t.Fatal(err)
	}
	for x := 0; x < 2; x++ {
		if got := r.Result.NRGBAAt(x, 0); got != animRed {
			t.Errorf("static cell %d = %v, want tile's own red image", x, got)
		}
	}
}
