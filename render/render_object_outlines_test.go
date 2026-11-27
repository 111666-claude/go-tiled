/*
Copyright (c) 2023 Lauris Bukšis <lauris@nix.lv>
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
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/lafriks/go-tiled"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loadOutlineTestRenderer(t *testing.T) *Renderer {
	t.Helper()

	tiledMap, err := tiled.LoadFile("../assets/test_render_object_outlines.tmx")
	require.NoError(t, err)

	renderer, err := NewRenderer(tiledMap)
	require.NoError(t, err)

	return renderer
}

func alphaAt(r *Renderer, x, y int) uint8 {
	return r.Result.NRGBAAt(x, y).A
}

func TestRenderer_RenderObjectGroupOutlines(t *testing.T) {
	renderer := loadOutlineTestRenderer(t)

	err := renderer.RenderObjectGroupOutlines(0, OutlineOptions{
		Color:     color.NRGBA{R: 0xff, A: 0xff},
		LineWidth: 1,
	})
	require.NoError(t, err)

	// Rectangle from (2,2) size 8x8: the outline passes through (2,2), the
	// corners and the opposite edges, while the interior stays transparent.
	for _, p := range []image.Point{
		{X: 2, Y: 2}, {X: 10, Y: 2}, {X: 2, Y: 10}, {X: 10, Y: 10},
		{X: 5, Y: 2}, {X: 5, Y: 10}, {X: 2, Y: 5}, {X: 10, Y: 5},
	} {
		assert.NotZero(t, alphaAt(renderer, p.X, p.Y), "outline pixel %v should be drawn", p)
	}
	assert.Zero(t, alphaAt(renderer, 5, 5), "rectangle interior must stay transparent")
	assert.Zero(t, alphaAt(renderer, 0, 0), "outside the rectangle must stay transparent")
}

func TestRenderer_RenderObjectGroupOutlinesClosedPolygon(t *testing.T) {
	renderer := loadOutlineTestRenderer(t)
	require.NoError(t, renderer.RenderObjectGroupOutlines(0, OutlineOptions{LineWidth: 1}))

	// Triangle from (16,2): (16,2)-(24,2)-(20,10). The closing edge runs from
	// (20,10) back to (16,2); its midpoint is opaque only because the path is
	// closed.
	assert.NotZero(t, alphaAt(renderer, 18, 6), "closing edge of a polygon must be drawn")
	assert.Zero(t, alphaAt(renderer, 20, 4), "triangle interior must stay transparent")
}

func TestRenderer_RenderObjectGroupOutlinesOpenPolyline(t *testing.T) {
	renderer := loadOutlineTestRenderer(t)
	require.NoError(t, renderer.RenderObjectGroupOutlines(1, OutlineOptions{LineWidth: 1}))

	// Polyline (16,24)-(24,24)-(20,32) is open: no edge from (20,32) to
	// (16,24).
	assert.Zero(t, alphaAt(renderer, 18, 28), "open polyline must not close itself")
	// The first and second segments are still drawn.
	assert.NotZero(t, alphaAt(renderer, 18, 24))
	assert.NotZero(t, alphaAt(renderer, 22, 28))
}

func TestRenderer_RenderObjectGroupOutlinesLineWidth(t *testing.T) {
	thin := loadOutlineTestRenderer(t)
	require.NoError(t, thin.RenderObjectGroupOutlines(1, OutlineOptions{Color: color.White, LineWidth: 1}))

	thick := loadOutlineTestRenderer(t)
	require.NoError(t, thick.RenderObjectGroupOutlines(1, OutlineOptions{Color: color.White, LineWidth: 4}))

	// Horizontal segment at y=16 from x=2..10: a 4px stroke reaches y=14..18.
	assert.Zero(t, alphaAt(thin, 5, 14), "1px stroke stays near the line")
	assert.NotZero(t, alphaAt(thick, 5, 14), "4px stroke covers both sides of the line")
}

func TestRenderer_RenderObjectGroupOutlinesVisibility(t *testing.T) {
	renderer := loadOutlineTestRenderer(t)

	err := renderer.RenderObjectGroupOutlines(0, OutlineOptions{Color: color.White, LineWidth: 1})
	require.NoError(t, err)

	// Object 4 is hidden at (32,2)..(40,10); its outline must not be drawn.
	assert.Zero(t, alphaAt(renderer, 32, 2), "hidden object must not be outlined")

	// Object 5 at (60,60) extends past the 64x64 canvas; the on-canvas part is
	// drawn and nothing panics while clipping.
	assert.NotZero(t, alphaAt(renderer, 60, 60), "clipped outline is still drawn")
	assert.Zero(t, alphaAt(renderer, 63, 63), "clipped rectangle interior stays transparent")

	// Object 6 sits fully off-canvas: every pixel is skipped safely.
	assert.Zero(t, alphaAt(renderer, 0, 0), "off-canvas object must not wrap or panic")

	// Now hide the whole group: nothing may be drawn.
	hidden := loadOutlineTestRenderer(t)
	hidden.m.ObjectGroups[0].Visible = false
	require.NoError(t, hidden.RenderObjectGroupOutlines(0, OutlineOptions{LineWidth: 1}))
	assert.Zero(t, alphaAt(hidden, 2, 2), "hidden group must not be outlined")
}

func TestRenderer_RenderObjectGroupOutlinesOpacity(t *testing.T) {
	renderer := loadOutlineTestRenderer(t)
	renderer.m.ObjectGroups[0].Opacity = 0.5

	require.NoError(t, renderer.RenderObjectGroupOutlines(0, OutlineOptions{
		Color:     color.NRGBA{A: 0xff},
		LineWidth: 1,
	}))

	// Half opacity on a fully transparent canvas gives half alpha. Pick a
	// pixel covered by a single edge so overlapping segments do not add up.
	got := renderer.Result.NRGBAAt(5, 2)
	assert.InDelta(t, 127, int(got.A), 2)
}

func TestRenderer_RenderObjectGroupOutlinesEllipse(t *testing.T) {
	renderer := loadOutlineTestRenderer(t)

	require.NoError(t, renderer.RenderObjectGroupOutlines(0, OutlineOptions{LineWidth: 1}))

	// Ellipse fills (40,24)..(48,30): the center of the left edge is on the
	// ellipse, the center of the box is not.
	assert.NotZero(t, alphaAt(renderer, 40, 27), "ellipse boundary must be outlined")
	assert.NotZero(t, alphaAt(renderer, 44, 24), "ellipse boundary must be outlined")
	assert.Zero(t, alphaAt(renderer, 44, 27), "ellipse interior stays transparent")
	// The corners of the bounding box are outside the ellipse.
	assert.Zero(t, alphaAt(renderer, 40, 24), "ellipse must not be drawn as a rectangle")
}

func TestRenderer_RenderObjectGroupOutlinesRotation(t *testing.T) {
	renderer := loadOutlineTestRenderer(t)

	require.NoError(t, renderer.RenderObjectGroupOutlines(0, OutlineOptions{LineWidth: 1}))

	// Object 3 is a 4x4 square at (8,8) rotated 90 degrees clockwise around its
	// origin, so its corners land on (8,8), (8,12), (4,12), (4,8).
	assert.NotZero(t, alphaAt(renderer, 4, 8), "rotated corner must be outlined")
	assert.NotZero(t, alphaAt(renderer, 8, 12), "rotated corner must be outlined")
	assert.Zero(t, alphaAt(renderer, 5, 11), "rotated square interior stays transparent")
}

func TestRenderer_RenderObjectGroupOutlinesDoesNotTouchTileObjects(t *testing.T) {
	tiledMap, err := tiled.LoadFile("../assets/test_render_objects.tmx")
	require.NoError(t, err)

	renderer, err := NewRenderer(tiledMap)
	require.NoError(t, err)

	baseline, err := NewRenderer(tiledMap)
	require.NoError(t, err)

	require.NoError(t, baseline.RenderObjectGroup(0))
	require.NoError(t, renderer.RenderObjectGroup(0))

	// Same gid tile objects as before: outlining does not redraw them.
	assert.Equal(t, baseline.Result.Pix, renderer.Result.Pix)

	// All objects in this map are tile objects, so adding shape outlines leaves
	// the render untouched.
	require.NoError(t, renderer.RenderObjectGroupOutlines(0, OutlineOptions{LineWidth: 1}))
	assert.Equal(t, baseline.Result.Pix, renderer.Result.Pix)
}

func TestRenderer_RenderObjectGroupOutlinesDefaultResultUnchanged(t *testing.T) {
	renderer := loadOutlineTestRenderer(t)
	before := append([]byte(nil), renderer.Result.Pix...)

	// Rendering other things after clear must not implicitly add outlines.
	require.NoError(t, renderer.RenderVisibleLayers())

	assert.Equal(t, before, renderer.Result.Pix)
}

func TestRenderer_ObjectOutlinesField(t *testing.T) {
	renderer := loadOutlineTestRenderer(t)
	renderer.ObjectOutlines = &OutlineOptions{Color: color.White, LineWidth: 1}

	// The regular object group render picks the option up without a separate
	// outline call.
	require.NoError(t, renderer.RenderObjectGroup(0))
	assert.NotZero(t, alphaAt(renderer, 2, 2))
	assert.Zero(t, alphaAt(renderer, 5, 5))

	// Visible-layer convenience entry points also see it.
	renderer.Clear()
	require.NoError(t, renderer.RenderVisibleLayersAndObjectGroups())
	assert.NotZero(t, alphaAt(renderer, 2, 2))
}

func TestRenderer_RenderObjectGroupOutlinesSavesPng(t *testing.T) {
	renderer := loadOutlineTestRenderer(t)
	require.NoError(t, renderer.RenderObjectGroupOutlines(0, OutlineOptions{
		Color:     color.NRGBA{R: 0xff, G: 0xff, A: 0xff},
		LineWidth: 1,
	}))

	w, err := os.Create(filepath.Join(t.TempDir(), "test_render_object_outlines.png"))
	require.NoError(t, err)
	defer w.Close()

	require.NoError(t, renderer.SaveAsPng(w))
}

func TestRenderer_RenderObjectGroupOutlinesGroupLayer(t *testing.T) {
	renderer := loadOutlineTestRenderer(t)

	// Move the hitbox group under a half-transparent, offset group layer.
	hitboxes := renderer.m.ObjectGroups[0]
	renderer.m.ObjectGroups = renderer.m.ObjectGroups[1:]
	renderer.m.Groups = []*tiled.Group{{
		Visible:      true,
		Opacity:      0.5,
		OffsetX:      16,
		OffsetY:      16,
		ObjectGroups: []*tiled.ObjectGroup{hitboxes},
	}}

	require.NoError(t, renderer.RenderVisibleObjectGroupOutlines(OutlineOptions{LineWidth: 1}))

	// The rectangle moved by the group offset and is half transparent.
	assert.Zero(t, alphaAt(renderer, 2, 2), "group offset must move the outline")
	got := renderer.Result.NRGBAAt(22, 18)
	assert.NotZero(t, got.A, "offset rectangle corner must be outlined")
	assert.InDelta(t, 127, int(got.A), 2, "group opacity must apply")

	// Hidden groups are skipped entirely.
	renderer.m.Groups[0].Visible = false
	renderer.Clear()
	require.NoError(t, renderer.RenderVisibleObjectGroupOutlines(OutlineOptions{LineWidth: 1}))
	assert.Zero(t, alphaAt(renderer, 18, 18), "hidden group must not be outlined")
}

func TestRenderer_RenderVisibleObjectGroupOutlines(t *testing.T) {
	renderer := loadOutlineTestRenderer(t)

	require.NoError(t, renderer.RenderVisibleObjectGroupOutlines(OutlineOptions{LineWidth: 1}))

	// Both object groups are visible and both contain shapes.
	assert.NotZero(t, alphaAt(renderer, 2, 2))
	assert.NotZero(t, alphaAt(renderer, 18, 24))
}
