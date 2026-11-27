/*
Copyright (c) 2017 Lauris Bukšis <lauris@nix.lv>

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

	// ErrUnsupportedBlendMode represents an error in the unsupported layer blend mode.
	ErrUnsupportedBlendMode = errors.New("tiled/render: unsupported blend mode")
)

// RendererEngine is the interface implemented by objects that provide rendering engine for Tiled maps.
type RendererEngine interface {
	Init(m *tiled.Map)
	GetFinalImageSize() image.Rectangle
	RotateTileImage(tile *tiled.LayerTile, img image.Image) image.Image
	// GetTilePosition returns the top-left position at which a tile image of the given
	// size should be drawn for grid cell (x, y). imgSize is passed through (rather than
	// assumed to match the map's nominal tile width/height) because tile images commonly
	// differ in size from the grid cell, e.g. tall isometric wall/structure tiles that
	// must remain anchored to the bottom of their cell per the Tiled spec.
	GetTilePosition(x, y int, imgSize image.Point) image.Point
	// PixelToScreenCoords converts an object's raw x/y position, as stored in the TMX
	// file, into final screen pixel coordinates. Per the Tiled spec, object positions
	// are stored in the map's unprojected pixel space rather than already-projected
	// screen space, so orientations that reshape the grid (e.g. isometric) must project
	// them the same way tile positions are projected.
	PixelToScreenCoords(x, y float64) (float64, float64)
	// GetObjectAnchor returns the point within a tile object's (unrotated) image,
	// sized imgSize, that should align to the object's projected screen position.
	// Per the Tiled spec this is orientation-dependent: bottom-left for orthogonal
	// maps, bottom-center for isometric maps.
	GetObjectAnchor(imgSize image.Point) image.Point
}

// Renderer represents an rendering engine.
type Renderer struct {
	m         *tiled.Map
	Result    *image.NRGBA // The image result after rendering using the Render functions.
	tileCache map[uint32]image.Image
	engine    RendererEngine
	fs        fs.FS
}

// NewRenderer creates new rendering engine instance.
func NewRenderer(m *tiled.Map) (*Renderer, error) {
	return NewRendererWithFileSystem(m, nil)
}

// NewRendererWithFileSystem creates new rendering engine instance with a custom file system.
func NewRendererWithFileSystem(m *tiled.Map, fs fs.FS) (*Renderer, error) {
	r := &Renderer{m: m, tileCache: make(map[uint32]image.Image), fs: fs}
	switch r.m.Orientation {
	case "orthogonal":
		r.engine = &OrthogonalRendererEngine{}
	case "isometric":
		r.engine = &IsometricRendererEngine{}
	default:
		return nil, ErrUnsupportedOrientation
	}

	r.engine.Init(r.m)
	r.Clear()

	return r, nil
}

func (r *Renderer) open(f string) (io.ReadCloser, error) {
	if r.fs == nil {
		return os.Open(filepath.FromSlash(f))
	}
	return r.fs.Open(filepath.ToSlash(f))
}

func (r *Renderer) getTileImage(tile *tiled.LayerTile) (image.Image, error) {
	timg, ok := r.tileCache[tile.Tileset.FirstGID+tile.ID]
	if ok {
		return r.engine.RotateTileImage(tile, timg), nil
	}
	// Precache all tiles in tileset
	if tile.Tileset.Image == nil {
		for i := 0; i < len(tile.Tileset.Tiles); i++ {
			if tile.Tileset.Tiles[i].ID == tile.ID {
				sf, err := r.open(tile.Tileset.GetFileFullPath(tile.Tileset.Tiles[i].Image.Source))
				if err != nil {
					return nil, err
				}
				defer sf.Close()
				timg, _, err = image.Decode(sf)
				if err != nil {
					return nil, err
				}
				r.tileCache[tile.Tileset.FirstGID+tile.ID] = timg
			}
		}
	} else {
		sf, err := r.open(tile.Tileset.GetFileFullPath(tile.Tileset.Image.Source))
		if err != nil {
			return nil, err
		}
		defer sf.Close()

		img, _, err := image.Decode(sf)
		if err != nil {
			return nil, err
		}

		for i := uint32(0); i < uint32(tile.Tileset.TileCount); i++ {
			rect := tile.Tileset.GetTileRect(i)
			r.tileCache[i+tile.Tileset.FirstGID] = imaging.Crop(img, rect)
			if tile.ID == i {
				timg = r.tileCache[i+tile.Tileset.FirstGID]
			}
		}
	}

	return r.engine.RotateTileImage(tile, timg), nil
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

	// Layers with a non-normal blend mode are first rendered into their own
	// buffer (applying tile alpha and layer opacity) and then composited over
	// the accumulated result using the blend mode semantics.
	target := r.Result
	var blend blendFunc
	switch layer.BlendMode {
	case "", "normal":
	case "multiply":
		blend = blendMultiply
	case "screen":
		blend = blendScreen
	default:
		return fmt.Errorf("%w: %q", ErrUnsupportedBlendMode, layer.BlendMode)
	}
	if blend != nil {
		target = image.NewNRGBA(r.Result.Bounds())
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

			pos := r.engine.GetTilePosition(x, y, img.Bounds().Size())
			rect := image.Rectangle{Min: pos, Max: pos.Add(img.Bounds().Size())}

			if layer.Opacity < 1 {
				mask := image.NewUniform(color.Alpha{uint8(layer.Opacity * 255)})

				draw.DrawMask(target, rect, img, img.Bounds().Min, mask, mask.Bounds().Min, draw.Over)
			} else {
				draw.Draw(target, rect, img, img.Bounds().Min, draw.Over)
			}

			i++
		}
	}

	if blend != nil {
		compositeBlend(r.Result, target, blend)
	}

	return nil
}

// blendFunc blends a backdrop color channel cb with a source color channel cs,
// all normalized to the 0-1 range.
type blendFunc func(cb, cs float64) float64

// blendMultiply multiplies the backdrop and source color channels.
func blendMultiply(cb, cs float64) float64 {
	return cb * cs
}

// blendScreen inverts, multiplies and inverts the backdrop and source color channels.
func blendScreen(cb, cs float64) float64 {
	return 1 - (1-cb)*(1-cs)
}

// compositeBlend composites the src layer buffer over dst using the given blend
// function. Source pixels carry both their tile alpha and the layer opacity.
// The blend is applied between the source color and the backdrop color and the
// result is composited with source-over, following the PDF/CSS blend model:
//
//	αo = αs + αb·(1-αs)
//	Co = [αs·(1-αb)·Cs + αs·αb·B(Cb,Cs) + (1-αs)·αb·Cb] / αo
func compositeBlend(dst, src *image.NRGBA, blend blendFunc) {
	bounds := src.Bounds().Intersect(dst.Bounds())
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			si := src.PixOffset(x, y)
			sa := float64(src.Pix[si+3]) / 0xff
			if sa == 0 {
				continue
			}

			di := dst.PixOffset(x, y)
			da := float64(dst.Pix[di+3]) / 0xff
			oa := sa + da*(1-sa)
			for c := 0; c < 3; c++ {
				cs := float64(src.Pix[si+c]) / 0xff
				cb := float64(dst.Pix[di+c]) / 0xff
				co := (sa*(1-da)*cs + sa*da*blend(cb, cs) + (1-sa)*da*cb) / oa
				dst.Pix[di+c] = uint8(co*0xff + 0.5)
			}
			dst.Pix[di+3] = uint8(oa*0xff + 0.5)
		}
	}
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
