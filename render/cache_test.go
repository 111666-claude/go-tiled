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

	"github.com/disintegration/imaging"
	"github.com/lafriks/go-tiled"
)

// cacheTestAtlas builds an rows×cols grid atlas whose tile at (row, col) is a
// solid color derived from its tile ID. Every tile is tileW×tileH.
func cacheTestAtlas(cols, rows, tileW, tileH int) (*image.NRGBA, []color.NRGBA) {
	atlas := image.NewNRGBA(image.Rect(0, 0, cols*tileW, rows*tileH))
	colors := make([]color.NRGBA, cols*rows)
	for id := range colors {
		c := color.NRGBA{
			R: uint8((id * 37) % 256),
			G: uint8((id * 59) % 256),
			B: uint8((id * 83) % 256),
			A: 255,
		}
		colors[id] = c
		x := (id % cols) * tileW
		y := (id / cols) * tileH
		for py := y; py < y+tileH; py++ {
			for px := x; px < x+tileW; px++ {
				atlas.SetNRGBA(px, py, c)
			}
		}
	}
	return atlas, colors
}

func cacheTestPNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// newCacheTestRenderer assembles a renderer over an in-memory file system.
// The map is a 1×1 grid drawing exactly one tile.
func newCacheTestRenderer(t *testing.T, m *tiled.Map, files map[string]image.Image) *Renderer {
	t.Helper()
	mapFS := fstest.MapFS{}
	for name, img := range files {
		mapFS[name] = &fstest.MapFile{Data: cacheTestPNG(t, img)}
	}
	r, err := NewRendererWithFileSystem(m, mapFS)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func cacheTestMap(ts *tiled.Tileset, gridSize int, tiles ...*tiled.LayerTile) *tiled.Map {
	return &tiled.Map{
		Orientation: "orthogonal",
		Width:       1,
		Height:      1,
		TileWidth:   gridSize,
		TileHeight:  gridSize,
		Tilesets:    []*tiled.Tileset{ts},
		Layers: []*tiled.Layer{{
			Visible: true,
			Opacity: 1,
			Tiles:   tiles,
		}},
	}
}

func cacheTestAtlasTileset(firstGID uint32, cols, rows, tileW, tileH int) *tiled.Tileset {
	return &tiled.Tileset{
		FirstGID:     firstGID,
		Name:         "atlas",
		TileWidth:    tileW,
		TileHeight:   tileH,
		TileCount:    cols * rows,
		Columns:      cols,
		Image:        &tiled.Image{Source: "atlas.png", Width: cols * tileW, Height: rows * tileH},
		SourceLoaded: true,
	}
}

func assertSameImage(t *testing.T, want, got image.Image) {
	t.Helper()
	wb, gb := want.Bounds(), got.Bounds()
	if wb.Size() != gb.Size() {
		t.Fatalf("size mismatch: want %v, got %v", wb.Size(), gb.Size())
	}
	for y := 0; y < wb.Dy(); y++ {
		for x := 0; x < wb.Dx(); x++ {
			wantR, wantG, wantB, wantA := want.At(wb.Min.X+x, wb.Min.Y+y).RGBA()
			gotR, gotG, gotB, gotA := got.At(gb.Min.X+x, gb.Min.Y+y).RGBA()
			if wantR != gotR || wantG != gotG || wantB != gotB || wantA != gotA {
				t.Fatalf("pixel (%d,%d) mismatch: want %v, got %v",
					x, y, want.At(wb.Min.X+x, wb.Min.Y+y), got.At(gb.Min.X+x, gb.Min.Y+y))
			}
		}
	}
}

// cloneNRGBA returns a deep copy of img.
func cloneNRGBA(img *image.NRGBA) *image.NRGBA {
	clone := image.NewNRGBA(img.Bounds())
	copy(clone.Pix, img.Pix)
	return clone
}

func TestTileCacheCropsOnlyUsedTiles(t *testing.T) {
	atlas, colors := cacheTestAtlas(32, 32, 32, 32) // 32×32 grid = 1024 tiles
	ts := cacheTestAtlasTileset(1, 32, 32, 32, 32)
	m := cacheTestMap(ts, 32, &tiled.LayerTile{ID: 0, Tileset: ts})

	r := newCacheTestRenderer(t, m, map[string]image.Image{"atlas.png": atlas})
	if got := r.TileCacheSize(); got != 0 {
		t.Fatalf("expected empty tile cache before rendering, got %d", got)
	}

	if err := r.RenderLayer(0); err != nil {
		t.Fatal(err)
	}

	if got := r.TileCacheSize(); got != 1 {
		t.Fatalf("expected exactly 1 cached tile after drawing one tile, got %d", got)
	}
	if got := r.SourceCacheSize(); got != 1 {
		t.Fatalf("expected exactly 1 cached source image, got %d", got)
	}

	// The drawn pixels must match a direct crop of the atlas.
	want := imaging.Crop(atlas, ts.GetTileRect(0))
	assertSameImage(t, want, r.Result.SubImage(image.Rect(0, 0, 32, 32)))
	if got := r.Result.NRGBAAt(5, 5); got != colors[0] {
		t.Fatalf("unexpected tile 0 pixel: got %v, want %v", got, colors[0])
	}
}

func TestTileCacheGrowsWithUsedTiles(t *testing.T) {
	const cols, rows = 32, 32
	atlas, colors := cacheTestAtlas(cols, rows, 16, 16)
	ts := cacheTestAtlasTileset(1, cols, rows, 16, 16)

	// Draw five distinct tiles in a 5×1 map.
	tiles := make([]*tiled.LayerTile, 5)
	for i := range tiles {
		tiles[i] = &tiled.LayerTile{ID: uint32(i * 7), Tileset: ts}
	}
	m := cacheTestMap(ts, 16, tiles...)
	m.Width = 5

	r := newCacheTestRenderer(t, m, map[string]image.Image{"atlas.png": atlas})
	if err := r.RenderLayer(0); err != nil {
		t.Fatal(err)
	}

	if got := r.TileCacheSize(); got != 5 {
		t.Fatalf("expected 5 cached tiles, got %d", got)
	}
	for i, tile := range tiles {
		want := imaging.Crop(atlas, ts.GetTileRect(tile.ID))
		cell := image.Rect(i*16, 0, (i+1)*16, 16)
		assertSameImage(t, want, r.Result.SubImage(cell))
		if got := r.Result.NRGBAAt(i*16+1, 1); got != colors[tile.ID] {
			t.Fatalf("tile %d pixel mismatch: got %v, want %v", i, got, colors[tile.ID])
		}
	}
}

func TestTileCacheReuseIsPixelIdentical(t *testing.T) {
	atlas, _ := cacheTestAtlas(4, 4, 8, 8)
	ts := cacheTestAtlasTileset(1, 4, 4, 8, 8)
	m := cacheTestMap(ts, 8, &tiled.LayerTile{ID: 5, Tileset: ts})

	r := newCacheTestRenderer(t, m, map[string]image.Image{"atlas.png": atlas})

	if err := r.RenderLayer(0); err != nil {
		t.Fatal(err)
	}
	first := cloneNRGBA(r.Result)
	size := r.TileCacheSize()

	if err := r.RenderLayer(0); err != nil {
		t.Fatal(err)
	}
	assertSameImage(t, first, r.Result)
	if got := r.TileCacheSize(); got != size {
		t.Fatalf("repeat render changed cache size from %d to %d", size, got)
	}

	// Clearing and re-rendering must produce the same result.
	r.Clear()
	r.ClearCaches()
	if got := r.TileCacheSize(); got != 0 {
		t.Fatalf("expected empty tile cache after ClearCaches, got %d", got)
	}
	if err := r.RenderLayer(0); err != nil {
		t.Fatal(err)
	}
	assertSameImage(t, first, r.Result)
}

func TestTileCacheFlipsMatchDirectTransforms(t *testing.T) {
	atlas, _ := cacheTestAtlas(2, 2, 8, 8)
	ts := cacheTestAtlasTileset(1, 2, 2, 8, 8)
	base := imaging.Crop(atlas, ts.GetTileRect(1))

	cases := []struct {
		name string
		tile tiled.LayerTile
		want image.Image
	}{
		{"none", tiled.LayerTile{ID: 1, Tileset: ts}, base},
		{"horizontal", tiled.LayerTile{ID: 1, Tileset: ts, HorizontalFlip: true}, imaging.FlipH(base)},
		{"vertical", tiled.LayerTile{ID: 1, Tileset: ts, VerticalFlip: true}, imaging.FlipV(base)},
		{"both", tiled.LayerTile{ID: 1, Tileset: ts, HorizontalFlip: true, VerticalFlip: true}, imaging.FlipV(imaging.FlipH(base))},
		{"diagonal", tiled.LayerTile{ID: 1, Tileset: ts, DiagonalFlip: true}, imaging.FlipH(imaging.Rotate90(base))},
		{
			"all",
			tiled.LayerTile{ID: 1, Tileset: ts, HorizontalFlip: true, VerticalFlip: true, DiagonalFlip: true},
			imaging.FlipV(imaging.FlipH(imaging.FlipH(imaging.Rotate90(base)))),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tile := tc.tile
			m := cacheTestMap(ts, 8, &tile)
			r := newCacheTestRenderer(t, m, map[string]image.Image{"atlas.png": atlas})
			if err := r.RenderLayer(0); err != nil {
				t.Fatal(err)
			}
			assertSameImage(t, tc.want, r.Result.SubImage(image.Rect(0, 0, 8, 8)))
		})
	}
}

func TestTileCacheMultipleTilesets(t *testing.T) {
	atlasA, colorsA := cacheTestAtlas(2, 2, 8, 8)
	atlasB, _ := cacheTestAtlas(2, 2, 8, 8)
	// Make the two atlases distinguishable.
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			atlasB.SetNRGBA(x, y, color.NRGBA{R: 255, G: uint8(x * 8), B: uint8(y * 8), A: 255})
		}
	}

	tsA := cacheTestAtlasTileset(1, 2, 2, 8, 8)
	tsA.Image.Source = "a.png"
	tsB := cacheTestAtlasTileset(100, 2, 2, 8, 8)
	tsB.Image.Source = "b.png"

	tiles := []*tiled.LayerTile{
		{ID: 0, Tileset: tsA},
		{ID: 0, Tileset: tsB},
		{ID: 1, Tileset: tsA},
	}
	m := cacheTestMap(tsA, 8, tiles...)
	m.Width = 3
	m.Tilesets = []*tiled.Tileset{tsA, tsB}

	r := newCacheTestRenderer(t, m, map[string]image.Image{"a.png": atlasA, "b.png": atlasB})
	if err := r.RenderLayer(0); err != nil {
		t.Fatal(err)
	}

	assertSameImage(t, imaging.Crop(atlasA, tsA.GetTileRect(0)), r.Result.SubImage(image.Rect(0, 0, 8, 8)))
	assertSameImage(t, imaging.Crop(atlasB, tsB.GetTileRect(0)), r.Result.SubImage(image.Rect(8, 0, 16, 8)))
	assertSameImage(t, imaging.Crop(atlasA, tsA.GetTileRect(1)), r.Result.SubImage(image.Rect(16, 0, 24, 8)))

	if got := r.Result.NRGBAAt(1, 1); got != colorsA[0] {
		t.Fatalf("tileset A tile 0 pixel mismatch: got %v, want %v", got, colorsA[0])
	}
	if got, want := r.Result.NRGBAAt(9, 1), atlasB.NRGBAAt(1, 1); got != want {
		t.Fatalf("tileset B tile 0 pixel mismatch: got %v, want %v", got, want)
	}
}

func TestTileCacheImageCollection(t *testing.T) {
	tileA := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	tileB := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			tileA.SetNRGBA(x, y, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
			tileB.SetNRGBA(x, y, color.NRGBA{R: 200, G: 100, B: 50, A: 255})
		}
	}

	ts := &tiled.Tileset{
		FirstGID:     1,
		Name:         "collection",
		TileWidth:    8,
		TileHeight:   8,
		TileCount:    2,
		SourceLoaded: true,
		Tiles: []*tiled.TilesetTile{
			{ID: 0, Image: &tiled.Image{Source: "tiles/0.png"}},
			{ID: 1, Image: &tiled.Image{Source: "tiles/1.png"}},
		},
	}

	tiles := []*tiled.LayerTile{
		{ID: 1, Tileset: ts},
		{ID: 0, Tileset: ts},
	}
	m := cacheTestMap(ts, 8, tiles...)
	m.Width = 2

	r := newCacheTestRenderer(t, m, map[string]image.Image{
		"tiles/0.png": tileA,
		"tiles/1.png": tileB,
	})
	if err := r.RenderLayer(0); err != nil {
		t.Fatal(err)
	}

	assertSameImage(t, tileB, r.Result.SubImage(image.Rect(0, 0, 8, 8)))
	assertSameImage(t, tileA, r.Result.SubImage(image.Rect(8, 0, 16, 8)))
	if got := r.TileCacheSize(); got != 2 {
		t.Fatalf("expected 2 cached collection tiles, got %d", got)
	}
}

func TestTileCacheInvalidTileID(t *testing.T) {
	atlas, _ := cacheTestAtlas(2, 2, 8, 8)
	ts := cacheTestAtlasTileset(1, 2, 2, 8, 8)

	// IDs outside the atlas.
	for _, id := range []uint32{4, 5, 1 << 20} {
		tile := &tiled.LayerTile{ID: id, Tileset: ts}
		m := cacheTestMap(ts, 8, tile)
		r := newCacheTestRenderer(t, m, map[string]image.Image{"atlas.png": atlas})

		for attempt := 0; attempt < 2; attempt++ {
			if err := r.RenderLayer(0); !errors.Is(err, ErrInvalidTileID) {
				t.Fatalf("tile ID %d: expected ErrInvalidTileID, got %v", id, err)
			}
			if got := r.TileCacheSize(); got != 0 {
				t.Fatalf("tile ID %d: invalid tile polluted cache with %d entries", id, got)
			}
		}
	}

	// A tile with no tileset at all.
	bare := &tiled.LayerTile{ID: 0}
	m := cacheTestMap(ts, 8, bare)
	r := newCacheTestRenderer(t, m, map[string]image.Image{"atlas.png": atlas})
	if err := r.RenderLayer(0); !errors.Is(err, ErrInvalidTileID) {
		t.Fatalf("expected ErrInvalidTileID for a tile without a tileset, got %v", err)
	}

	// An unknown ID in an image collection tileset.
	collection := &tiled.Tileset{
		FirstGID:     1,
		Name:         "collection",
		TileWidth:    8,
		TileHeight:   8,
		SourceLoaded: true,
		Tiles:        []*tiled.TilesetTile{{ID: 0, Image: &tiled.Image{Source: "tiles/0.png"}}},
	}
	tile := &tiled.LayerTile{ID: 9, Tileset: collection}
	m = cacheTestMap(collection, 8, tile)
	r = newCacheTestRenderer(t, m, map[string]image.Image{"tiles/0.png": atlas})
	if err := r.RenderLayer(0); !errors.Is(err, ErrInvalidTileID) {
		t.Fatalf("expected ErrInvalidTileID for unknown collection tile, got %v", err)
	}
}

func TestTileCacheBadImageIsStable(t *testing.T) {
	ts := cacheTestAtlasTileset(1, 2, 2, 8, 8)
	m := cacheTestMap(ts, 8, &tiled.LayerTile{ID: 0, Tileset: ts})

	mapFS := fstest.MapFS{"atlas.png": &fstest.MapFile{Data: []byte("not an image")}}
	r, err := NewRendererWithFileSystem(m, mapFS)
	if err != nil {
		t.Fatal(err)
	}

	for attempt := 0; attempt < 2; attempt++ {
		if err := r.RenderLayer(0); err == nil {
			t.Fatal("expected an error for an undecodable image")
		}
		if got := r.TileCacheSize(); got != 0 {
			t.Fatalf("failed decode polluted tile cache with %d entries", got)
		}
		if got := r.SourceCacheSize(); got != 0 {
			t.Fatalf("failed decode polluted source cache with %d entries", got)
		}
	}

	// A missing file behaves the same way.
	tsMissing := cacheTestAtlasTileset(1, 2, 2, 8, 8)
	tsMissing.Image.Source = "missing.png"
	mMissing := cacheTestMap(tsMissing, 8, &tiled.LayerTile{ID: 0, Tileset: tsMissing})
	rMissing := newCacheTestRenderer(t, mMissing, nil)
	if err := rMissing.RenderLayer(0); err == nil {
		t.Fatal("expected an error for a missing image file")
	}
	if got := rMissing.TileCacheSize(); got != 0 {
		t.Fatalf("missing file polluted tile cache with %d entries", got)
	}
}

func TestTileCacheBounded(t *testing.T) {
	const cols, rows = 8, 8
	atlas, colors := cacheTestAtlas(cols, rows, 8, 8)
	ts := cacheTestAtlasTileset(1, cols, rows, 8, 8)

	tiles := make([]*tiled.LayerTile, 6)
	for i := range tiles {
		tiles[i] = &tiled.LayerTile{ID: uint32(i), Tileset: ts}
	}
	m := cacheTestMap(ts, 8, tiles...)
	m.Width = len(tiles)

	r := newCacheTestRenderer(t, m, map[string]image.Image{"atlas.png": atlas})
	r.SetTileCacheSize(2)
	r.SetSourceCacheSize(1)

	if err := r.RenderLayer(0); err != nil {
		t.Fatal(err)
	}

	if got := r.TileCacheSize(); got > 2 {
		t.Fatalf("tile cache exceeded its bound: %d > 2", got)
	}
	if got := r.SourceCacheSize(); got > 1 {
		t.Fatalf("source cache exceeded its bound: %d > 1", got)
	}

	// Output stays identical regardless of eviction.
	for i, tile := range tiles {
		want := imaging.Crop(atlas, ts.GetTileRect(tile.ID))
		cell := image.Rect(i*8, 0, (i+1)*8, 8)
		assertSameImage(t, want, r.Result.SubImage(cell))
		if got := r.Result.NRGBAAt(i*8+1, 1); got != colors[tile.ID] {
			t.Fatalf("tile %d pixel mismatch after eviction: got %v, want %v", i, got, colors[tile.ID])
		}
	}

	// An unbounded cache keeps every distinct tile.
	r.SetTileCacheSize(-1)
	r.Clear()
	if err := r.RenderLayer(0); err != nil {
		t.Fatal(err)
	}
	if got := r.TileCacheSize(); got != len(tiles) {
		t.Fatalf("unbounded tile cache kept %d tiles, want %d", got, len(tiles))
	}

	// A zero-sized cache keeps nothing but still renders correctly.
	r.SetTileCacheSize(0)
	r.Clear()
	if err := r.RenderLayer(0); err != nil {
		t.Fatal(err)
	}
	if got := r.TileCacheSize(); got != 0 {
		t.Fatalf("zero-sized tile cache kept %d tiles", got)
	}
	for i, tile := range tiles {
		want := imaging.Crop(atlas, ts.GetTileRect(tile.ID))
		cell := image.Rect(i*8, 0, (i+1)*8, 8)
		assertSameImage(t, want, r.Result.SubImage(cell))
	}
}

func TestTileCacheClearVariants(t *testing.T) {
	atlas, _ := cacheTestAtlas(2, 2, 8, 8)
	ts := cacheTestAtlasTileset(1, 2, 2, 8, 8)
	m := cacheTestMap(ts, 8, &tiled.LayerTile{ID: 0, Tileset: ts})

	r := newCacheTestRenderer(t, m, map[string]image.Image{"atlas.png": atlas})
	if err := r.RenderLayer(0); err != nil {
		t.Fatal(err)
	}
	if r.TileCacheSize() != 1 || r.SourceCacheSize() != 1 {
		t.Fatalf("expected one tile and one source cached, got %d/%d", r.TileCacheSize(), r.SourceCacheSize())
	}

	r.ClearTileCache()
	if r.TileCacheSize() != 0 || r.SourceCacheSize() != 1 {
		t.Fatalf("ClearTileCache should keep sources: %d/%d", r.TileCacheSize(), r.SourceCacheSize())
	}

	r.ClearSourceCache()
	if r.TileCacheSize() != 0 || r.SourceCacheSize() != 0 {
		t.Fatalf("ClearSourceCache should empty sources: %d/%d", r.TileCacheSize(), r.SourceCacheSize())
	}

	// Source clearing must not invalidate already cropped tiles.
	if err := r.RenderLayer(0); err != nil {
		t.Fatal(err)
	}
	r.ClearSourceCache()
	if r.TileCacheSize() != 1 {
		t.Fatalf("ClearSourceCache dropped cropped tiles: %d", r.TileCacheSize())
	}
}

func TestTileCacheDefaultLimits(t *testing.T) {
	ts := cacheTestAtlasTileset(1, 1, 1, 8, 8)
	m := cacheTestMap(ts, 8, &tiled.LayerTile{ID: 0, Tileset: ts})
	r, err := NewRendererWithFileSystem(m, fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	if r.tileIndex.limit != DefaultTileCacheSize {
		t.Fatalf("default tile cache limit = %d, want %d", r.tileIndex.limit, DefaultTileCacheSize)
	}
	if r.sourceIndex.limit != DefaultSourceCacheSize {
		t.Fatalf("default source cache limit = %d, want %d", r.sourceIndex.limit, DefaultSourceCacheSize)
	}
}

func TestTileCacheZeroValueRenderer(t *testing.T) {
	// A Renderer built without NewRendererWithFileSystem has nil caches; it
	// must behave like a fresh bounded renderer rather than panicking.
	r := &Renderer{fs: nil}
	r.SetTileCacheSize(4)
	r.SetSourceCacheSize(2)
	if r.TileCacheSize() != 0 || r.SourceCacheSize() != 0 {
		t.Fatal("expected empty caches after sizing")
	}
	r.ClearCaches()
	if r.TileCacheSize() != 0 || r.SourceCacheSize() != 0 {
		t.Fatal("expected empty caches after clearing")
	}
}

func TestTileCacheMalformedAtlasIsStable(t *testing.T) {
	// No columns and no usable image geometry: the tile rect cannot be
	// computed. It must be reported, not panic, and must not be cached.
	ts := &tiled.Tileset{
		FirstGID:     1,
		Name:         "broken",
		TileWidth:    0,
		TileHeight:   0,
		TileCount:    4,
		Image:        &tiled.Image{Source: "broken.png"},
		SourceLoaded: true,
	}
	m := cacheTestMap(ts, 8, &tiled.LayerTile{ID: 0, Tileset: ts})
	r, err := NewRendererWithFileSystem(m, fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		if err := r.RenderLayer(0); !errors.Is(err, ErrInvalidTileID) {
			t.Fatalf("expected ErrInvalidTileID for a malformed atlas, got %v", err)
		}
		if got := r.TileCacheSize(); got != 0 {
			t.Fatalf("malformed atlas polluted tile cache with %d entries", got)
		}
	}
}

func TestTileCacheCollectionWithoutImage(t *testing.T) {
	ts := &tiled.Tileset{
		FirstGID:     1,
		Name:         "collection",
		TileWidth:    8,
		TileHeight:   8,
		SourceLoaded: true,
		Tiles:        []*tiled.TilesetTile{{ID: 0}},
	}
	m := cacheTestMap(ts, 8, &tiled.LayerTile{ID: 0, Tileset: ts})
	r, err := NewRendererWithFileSystem(m, fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.RenderLayer(0); !errors.Is(err, ErrInvalidTileID) {
		t.Fatalf("expected ErrInvalidTileID for a collection tile without an image, got %v", err)
	}
	if got := r.TileCacheSize(); got != 0 {
		t.Fatalf("invalid collection tile polluted tile cache with %d entries", got)
	}
}

func TestTileCacheLRUEvictionOrder(t *testing.T) {
	const cols, rows = 4, 4
	atlas, colors := cacheTestAtlas(cols, rows, 8, 8)
	ts := cacheTestAtlasTileset(1, cols, rows, 8, 8)

	tiles := []*tiled.LayerTile{
		{ID: 0, Tileset: ts},
		{ID: 1, Tileset: ts},
		{ID: 0, Tileset: ts}, // refresh 0 so 1 is now least recently used
	}
	m := cacheTestMap(ts, 8, tiles...)
	m.Width = 3

	r := newCacheTestRenderer(t, m, map[string]image.Image{"atlas.png": atlas})
	r.SetTileCacheSize(1)
	if err := r.RenderLayer(0); err != nil {
		t.Fatal(err)
	}
	if got := r.TileCacheSize(); got != 1 {
		t.Fatalf("expected a single cached tile, got %d", got)
	}
	// Tile 0 was used last, so it should be the survivor.
	if _, ok := r.tileCache[ts.FirstGID+0]; !ok {
		t.Fatalf("LRU evicted the most recently used tile: %v", r.tileCache)
	}
	for i, tile := range tiles {
		want := imaging.Crop(atlas, ts.GetTileRect(tile.ID))
		assertSameImage(t, want, r.Result.SubImage(image.Rect(i*8, 0, (i+1)*8, 8)))
		if got := r.Result.NRGBAAt(i*8+1, 1); got != colors[tile.ID] {
			t.Fatalf("tile %d pixel mismatch: got %v, want %v", i, got, colors[tile.ID])
		}
	}
}
