/*
Copyright (c) 2017 Lauris Bukšis-Haberkorns <lauris@nix.lv>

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
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/disintegration/imaging"
	"github.com/lafriks/go-tiled"
)

var (
	// ErrUnsupportedOrientation represents an error in the unsupported orientation for rendering.
	ErrUnsupportedOrientation = errors.New("tiled/render: unsupported orientation")
	// ErrUnsupportedRenderOrder represents an error in the unsupported order for rendering.
	ErrUnsupportedRenderOrder = errors.New("tiled/render: unsupported render order")

	// ErrOutOfBounds represents an error that the index is out of bounds
	ErrOutOfBounds = errors.New("tiled/render: index out of bounds")

	// ErrInvalidTileID represents an error that a layer tile's ID does not
	// address a tile that exists in its tileset.
	ErrInvalidTileID = errors.New("tiled/render: invalid tile ID")
)

// sourceCacheKey identifies a decoded tileset atlas image by its path. Two
// tilesets that reference the same atlas file share one decoded source, while
// different atlases stay independent.
type sourceCacheKey struct {
	path string
}

// RendererEngine is the interface implemented by objects that provide rendering engine for Tiled maps.
type RendererEngine interface {
	Init(m *tiled.Map)
	GetFinalImageSize() image.Rectangle
	RotateTileImage(tile *tiled.LayerTile, img image.Image) image.Image
	GetTilePosition(x, y int) image.Rectangle
}

// Renderer represents an rendering engine.
type Renderer struct {
	m         *tiled.Map
	Result    *image.NRGBA // The image result after rendering using the Render functions.
	tileCache map[uint32]image.Image
	// sourceCache holds the decoded tileset atlas images that tile crops are
	// taken from, so every crop of one atlas shares a single decoded image.
	sourceCache map[sourceCacheKey]image.Image
	// tileIndex and sourceIndex track least-recently-used order for the two
	// maps above and bound how many images each keeps.
	tileIndex   *cacheIndex[uint32]
	sourceIndex *cacheIndex[sourceCacheKey]
	engine      RendererEngine
	fs          fs.FS
}

// NewRenderer creates new rendering engine instance.
func NewRenderer(m *tiled.Map) (*Renderer, error) {
	return NewRendererWithFileSystem(m, nil)
}

// NewRendererWithFileSystem creates new rendering engine instance with a custom file system.
func NewRendererWithFileSystem(m *tiled.Map, fs fs.FS) (*Renderer, error) {
	r := &Renderer{
		m:           m,
		tileCache:   make(map[uint32]image.Image),
		sourceCache: make(map[sourceCacheKey]image.Image),
		tileIndex:   newCacheIndex[uint32](DefaultTileCacheSize),
		sourceIndex: newCacheIndex[sourceCacheKey](DefaultSourceCacheSize),
		fs:          fs,
	}
	if r.m.Orientation == "orthogonal" {
		r.engine = &OrthogonalRendererEngine{}
	} else {
		return nil, ErrUnsupportedOrientation
	}

	r.engine.Init(r.m)
	r.Clear()

	return r, nil
}

// SetTileCacheSize sets the maximum number of cropped tile images the
// renderer keeps. Tile images are only cropped when they are actually drawn,
// so this only bounds caches that grow from real usage. Passing a negative
// value disables eviction (unbounded); zero keeps no tile images cached.
// Changing the size keeps the most recently used entries and drops the rest.
func (r *Renderer) SetTileCacheSize(limit int) {
	r.ensureCaches()
	r.evictTiles(r.tileIndex.setLimit(limit))
}

// SetSourceCacheSize sets the maximum number of decoded tileset source images
// the renderer keeps. A negative value disables eviction (unbounded) and zero
// keeps no decoded sources, so every crop decodes its source file again.
// Changing the size keeps the most recently used entries and drops the rest.
func (r *Renderer) SetSourceCacheSize(limit int) {
	r.ensureCaches()
	r.evictSources(r.sourceIndex.setLimit(limit))
}

// ClearCaches drops all cropped tile images and decoded source images. Drawing
// afterwards re-decodes and re-crops exactly the tiles it needs, with the same
// pixels as before clearing.
func (r *Renderer) ClearCaches() {
	r.ClearTileCache()
	r.ClearSourceCache()
}

// ClearTileCache drops all cropped tile images while keeping decoded source
// images, so the next draw re-crops from memory instead of re-reading files.
func (r *Renderer) ClearTileCache() {
	limit := DefaultTileCacheSize
	if r.tileIndex != nil {
		limit = r.tileIndex.limit
	}
	r.tileCache = make(map[uint32]image.Image)
	r.tileIndex = newCacheIndex[uint32](limit)
}

// ClearSourceCache drops all decoded tileset source images while keeping the
// cropped tile images. Crops are independent copies, so already drawn tiles
// stay valid; only a crop not yet cached needs to decode its source again.
func (r *Renderer) ClearSourceCache() {
	limit := DefaultSourceCacheSize
	if r.sourceIndex != nil {
		limit = r.sourceIndex.limit
	}
	r.sourceCache = make(map[sourceCacheKey]image.Image)
	r.sourceIndex = newCacheIndex[sourceCacheKey](limit)
}

// TileCacheSize returns the number of cropped tile images currently cached.
func (r *Renderer) TileCacheSize() int {
	return len(r.tileCache)
}

// SourceCacheSize returns the number of decoded tileset source images
// currently cached.
func (r *Renderer) SourceCacheSize() int {
	return len(r.sourceCache)
}

func (r *Renderer) evictTiles(keys []uint32) {
	for _, key := range keys {
		delete(r.tileCache, key)
	}
}

func (r *Renderer) evictSources(keys []sourceCacheKey) {
	for _, key := range keys {
		delete(r.sourceCache, key)
	}
}

func (r *Renderer) open(f string) (io.ReadCloser, error) {
	if r.fs == nil {
		return os.Open(filepath.FromSlash(f))
	}
	return r.fs.Open(filepath.ToSlash(f))
}

// getTileImage returns the tile's image together with the engine-specific
// rotation for the tile's flips. Tile images are cropped from their tileset
// source on first use only, so drawing a single tile from a large atlas does
// not materialize the rest of the atlas.
func (r *Renderer) getTileImage(tile *tiled.LayerTile) (image.Image, error) {
	if tile == nil || tile.Tileset == nil {
		return nil, fmt.Errorf("%w: tile has no tileset", ErrInvalidTileID)
	}

	r.ensureCaches()

	key := tile.Tileset.FirstGID + tile.ID
	if img, ok := r.tileCache[key]; ok {
		r.evictTiles(r.tileIndex.record(key))
		return r.engine.RotateTileImage(tile, img), nil
	}

	img, err := r.loadTileImage(tile)
	if err != nil {
		return nil, err
	}

	r.tileCache[key] = img
	r.evictTiles(r.tileIndex.record(key))

	return r.engine.RotateTileImage(tile, img), nil
}

// ensureCaches lazily initializes the cache fields so a Renderer assembled
// outside NewRendererWithFileSystem still behaves as a bounded cache instead
// of panicking.
func (r *Renderer) ensureCaches() {
	if r.tileCache == nil {
		r.tileCache = make(map[uint32]image.Image)
	}
	if r.sourceCache == nil {
		r.sourceCache = make(map[sourceCacheKey]image.Image)
	}
	if r.tileIndex == nil {
		r.tileIndex = newCacheIndex[uint32](DefaultTileCacheSize)
	}
	if r.sourceIndex == nil {
		r.sourceIndex = newCacheIndex[sourceCacheKey](DefaultSourceCacheSize)
	}
}

// loadTileImage produces the unflipped tile image, either by cropping the
// tileset atlas or by decoding the tile's own image collection entry. Errors
// for invalid IDs and undecodable images are returned before anything is
// cached, so a bad tile never leaves a partial cache entry.
func (r *Renderer) loadTileImage(tile *tiled.LayerTile) (image.Image, error) {
	ts := tile.Tileset
	if ts == nil {
		return nil, fmt.Errorf("%w: tile has no tileset", ErrInvalidTileID)
	}

	if ts.Image == nil {
		return r.loadImageCollectionTile(ts, tile.ID)
	}

	if ts.TileCount > 0 && uint64(tile.ID) >= uint64(ts.TileCount) {
		return nil, fmt.Errorf("%w: tile %d is outside tileset %q (tile count %d)",
			ErrInvalidTileID, tile.ID, ts.Name, ts.TileCount)
	}
	if err := checkAtlasGeometry(ts); err != nil {
		return nil, err
	}

	atlas, err := r.loadSource(sourceCacheKey{path: ts.GetFileFullPath(ts.Image.Source)})
	if err != nil {
		return nil, err
	}

	crop := imaging.Crop(atlas, ts.GetTileRect(tile.ID))
	if crop.Bounds().Empty() {
		return nil, fmt.Errorf("%w: tile %d is outside the image of tileset %q",
			ErrInvalidTileID, tile.ID, ts.Name)
	}

	return crop, nil
}

// checkAtlasGeometry rejects atlas tilesets whose dimensions would make
// Tileset.GetTileRect divide by zero. Such a tileset could never have produced
// a valid crop, so reporting it is more useful than a panic.
func checkAtlasGeometry(ts *tiled.Tileset) error {
	if ts.Columns > 0 {
		return nil
	}
	tileStep := ts.TileWidth + ts.Spacing
	if ts.Image.Width <= 0 || tileStep <= 0 || ts.Image.Width/tileStep <= 0 {
		return fmt.Errorf("%w: tileset %q has no usable atlas geometry (image width %d, tile width %d, spacing %d)",
			ErrInvalidTileID, ts.Name, ts.Image.Width, ts.TileWidth, ts.Spacing)
	}
	return nil
}

// loadImageCollectionTile decodes the single image that an image collection
// tileset associates with the given tile ID. Unlike atlas tiles, the decoded
// image is the tile itself, so it is only held in the tile cache.
func (r *Renderer) loadImageCollectionTile(ts *tiled.Tileset, id uint32) (image.Image, error) {
	var match *tiled.TilesetTile
	for _, tsTile := range ts.Tiles {
		if tsTile.ID == id {
			// A malformed tileset may repeat an ID; the last definition wins,
			// matching the order in which the original decoder cached them.
			match = tsTile
		}
	}

	if match == nil {
		return nil, fmt.Errorf("%w: tile %d not found in tileset %q", ErrInvalidTileID, id, ts.Name)
	}
	if match.Image == nil {
		return nil, fmt.Errorf("%w: tile %d in tileset %q has no image", ErrInvalidTileID, id, ts.Name)
	}

	return r.decodeImage(ts.GetFileFullPath(match.Image.Source))
}

// loadSource returns the decoded image for key, decoding and caching it on a
// miss. Failed decodes are not cached, so a transiently bad file does not
// poison later draws.
func (r *Renderer) loadSource(key sourceCacheKey) (image.Image, error) {
	if img, ok := r.sourceCache[key]; ok {
		r.evictSources(r.sourceIndex.record(key))
		return img, nil
	}

	img, err := r.decodeImage(key.path)
	if err != nil {
		return nil, err
	}

	r.sourceCache[key] = img
	r.evictSources(r.sourceIndex.record(key))

	return img, nil
}

// decodeImage opens and decodes a single image file.
func (r *Renderer) decodeImage(path string) (image.Image, error) {
	sf, err := r.open(path)
	if err != nil {
		return nil, err
	}
	defer sf.Close()

	img, _, err := image.Decode(sf)
	if err != nil {
		return nil, err
	}

	return img, nil
}

func (r *Renderer) _renderLayer(layer *tiled.Layer) error {

	var xs, xe, xi, ys, ye, yi int
	if r.m.RenderOrder == "" || r.m.RenderOrder == "right-down" {
		xs = 0
		xe = r.m.Width
		xi = 1
		ys = 0
		ye = r.m.Height
		yi = 1
	} else {
		return ErrUnsupportedRenderOrder
	}

	i := 0
	for y := ys; y*yi < ye; y = y + yi {
		for x := xs; x*xi < xe; x = x + xi {
			if layer.Tiles[i].IsNil() {
				i++
				continue
			}

			img, err := r.getTileImage(layer.Tiles[i])
			if err != nil {
				return err
			}

			pos := r.engine.GetTilePosition(x, y)

			if layer.Opacity < 1 {
				mask := image.NewUniform(color.Alpha{uint8(layer.Opacity * 255)})

				draw.DrawMask(r.Result, pos, img, img.Bounds().Min, mask, mask.Bounds().Min, draw.Over)
			} else {
				draw.Draw(r.Result, pos, img, img.Bounds().Min, draw.Over)
			}

			i++
		}
	}

	return nil
}

// RenderGroupLayer renders single map layer in a certain group.
func (r *Renderer) RenderGroupLayer(groupID, layerID int) error {
	if groupID >= len(r.m.Groups) {
		return ErrOutOfBounds
	}
	group := r.m.Groups[groupID]

	if layerID >= len(group.Layers) {
		return ErrOutOfBounds
	}
	return r._renderLayer(group.Layers[layerID])
}

// RenderLayer renders single map layer.
func (r *Renderer) RenderLayer(id int) error {
	if id >= len(r.m.Layers) {
		return ErrOutOfBounds
	}
	return r._renderLayer(r.m.Layers[id])
}

// RenderVisibleLayers renders all visible map layers.
func (r *Renderer) RenderVisibleLayers() error {
	for i := range r.m.Layers {
		if !r.m.Layers[i].Visible {
			continue
		}

		if err := r.RenderLayer(i); err != nil {
			return err
		}
	}

	return nil
}

// Clear clears the render result to allow for separation of layers. For example, you can
// render a layer, make a copy of the render, clear the renderer, and repeat for each
// layer in the Map.
func (r *Renderer) Clear() {
	r.Result = image.NewNRGBA(r.engine.GetFinalImageSize())
}

// SaveAsPng writes rendered layers as PNG image to provided writer.
func (r *Renderer) SaveAsPng(w io.Writer) error {
	return png.Encode(w, r.Result)
}

// SaveAsJpeg writes rendered layers as JPEG image to provided writer.
func (r *Renderer) SaveAsJpeg(w io.Writer, options *jpeg.Options) error {
	return jpeg.Encode(w, r.Result, options)
}

// SaveAsGif writes rendered layers as GIF image to provided writer.
func (r *Renderer) SaveAsGif(w io.Writer, options *gif.Options) error {
	return gif.Encode(w, r.Result, options)
}
