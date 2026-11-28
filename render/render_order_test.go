/*
Copyright (c) 2023 Lauris Bukšis-Haberkorns <lauris@nix.lv>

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
	"image/color"
	"testing"

	"github.com/lafriks/go-tiled"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	red         = color.NRGBA{R: 0xff, A: 0xff}
	green       = color.NRGBA{G: 0xff, A: 0xff}
	blue        = color.NRGBA{B: 0xff, A: 0xff}
	yellow      = color.NRGBA{R: 0xff, G: 0xff, A: 0xff}
	transparent = color.NRGBA{}
)

func assertPixel(t *testing.T, r *Renderer, x, y int, expected color.NRGBA) {
	t.Helper()
	assert.Equal(t, expected, r.Result.NRGBAAt(x, y), "pixel at (%d, %d)", x, y)
}

// The map contains an object group with draworder="index" holding a red tile
// object (x=0, y=48) written before a blue one (x=16, y=32). The red object
// has the larger Y coordinate, so topdown sorting would draw it last (on
// top), while index order must draw the blue one last (on top).
func TestRenderer_DrawOrderIndex(t *testing.T) {
	tiledMap, err := tiled.LoadFile("../assets/test_draworder.tmx")
	require.NoError(t, err)

	renderer, err := NewRenderer(tiledMap)
	require.NoError(t, err)

	// draworder="index": objects are drawn in TMX file order, so the blue
	// object (written after the red one) covers the red one
	require.NoError(t, renderer.RenderObjectGroup(0))
	assertPixel(t, renderer, 24, 24, blue)        // overlap: blue on top
	assertPixel(t, renderer, 8, 40, red)          // red only
	assertPixel(t, renderer, 40, 8, blue)         // blue only
	assertPixel(t, renderer, 80, 16, transparent) // hidden object not drawn

	// draworder defaults to "topdown": objects are sorted by Y coordinate,
	// so the red object (larger Y) covers the blue one
	renderer.Clear()
	require.NoError(t, renderer.RenderObjectGroup(1))
	assertPixel(t, renderer, 24, 24, red) // overlap: red on top
	assertPixel(t, renderer, 8, 40, red)
	assertPixel(t, renderer, 40, 8, blue)

	// topdown with equal Y coordinates keeps the TMX file order stable, so
	// the blue object (last in file) ends up on top
	renderer.Clear()
	require.NoError(t, renderer.RenderObjectGroup(2))
	assertPixel(t, renderer, 8, 8, blue)

	// unsupported draw orders are reported, not silently misrendered
	renderer.Clear()
	assert.ErrorIs(t, renderer.RenderObjectGroup(3), ErrUnsupportedDrawOrder)
}

// The map composites, in TMX order: a green background tile layer, a group
// (yellow tile layer, then an object group with a blue object), an object
// layer with a red object, a foreground tile layer with a single blue tile,
// plus a hidden tile layer and a hidden object group that must be skipped.
func TestRenderer_RenderVisibleLayersAndObjectGroups(t *testing.T) {
	tiledMap, err := tiled.LoadFile("../assets/test_layer_order.tmx")
	require.NoError(t, err)

	renderer, err := NewRenderer(tiledMap)
	require.NoError(t, err)

	require.NoError(t, renderer.RenderVisibleLayersAndObjectGroups())

	// object layer is sandwiched between the two tile layers
	assertPixel(t, renderer, 48, 56, blue) // foreground tile covers red object
	assertPixel(t, renderer, 48, 72, red)  // red object covers background
	assertPixel(t, renderer, 48, 40, blue) // foreground tile covers background
	assertPixel(t, renderer, 16, 72, green)

	// nested group composited in TMX order at its position in the map
	assertPixel(t, renderer, 112, 104, blue)   // group object covers group tile
	assertPixel(t, renderer, 112, 120, yellow) // group tile covers background
	assertPixel(t, renderer, 112, 88, blue)    // group object covers background

	// hidden layers, hidden object groups and hidden objects are skipped
	assertPixel(t, renderer, 16, 16, green) // hidden tile layer not drawn
	assertPixel(t, renderer, 8, 8, green)   // hidden object not drawn
	assertPixel(t, renderer, 80, 48, green) // hidden object group not drawn
}
