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
	"image/color"
	"math"

	"github.com/lafriks/go-tiled"
)

// OutlineOptions controls how object outlines are drawn by the
// RenderObjectGroupOutlines family of functions.
type OutlineOptions struct {
	// Color is the outline color, including its alpha. A nil Color draws
	// opaque red.
	Color color.Color
	// LineWidth is the stroke width in map pixels. The stroke is centered on
	// the object geometry. Values <= 0 draw a one pixel wide outline.
	LineWidth float64
}

// objectProjector is implemented by renderer engines that project map pixel
// coordinates into final image coordinates. Orthogonal maps use identity
// projection; other orientations can translate or shear points. Keeping this
// optional means existing custom engines keep compiling.
type objectProjector interface {
	PixelToScreenCoords(x, y float64) (float64, float64)
}

// RenderVisibleObjectGroupOutlines draws outlines for every object in every
// visible object group, including object groups nested inside visible group
// layers. Hidden object groups and hidden objects are skipped, and layer
// opacity and offsets are applied to the outlines.
//
// Only shape objects (rectangles, closed polygons, open polylines and
// ellipses) are outlined. Tile objects (objects with a GID) are left to the
// regular tile rendering functions and are not modified here.
func (r *Renderer) RenderVisibleObjectGroupOutlines(options OutlineOptions) error {
	for i := range r.m.ObjectGroups {
		if err := r.RenderObjectGroupOutlines(i, options); err != nil {
			return err
		}
	}
	for i := range r.m.Groups {
		if err := r._renderGroupOutlines(r.m.Groups[i], options, 1, 0, 0); err != nil {
			return err
		}
	}
	return nil
}

// _renderGroupOutlines walks a group layer hierarchy and outlines the objects of
// every visible object group, folding in each visible group's opacity and
// offset. The inherited values come from the enclosing groups.
func (r *Renderer) _renderGroupOutlines(group *tiled.Group, options OutlineOptions, inheritedOpacity, inheritedOffsetX, inheritedOffsetY float64) error {
	if !group.Visible {
		return nil
	}

	opacity := inheritedOpacity * float64(group.Opacity)
	offsetX := inheritedOffsetX + float64(group.OffsetX)
	offsetY := inheritedOffsetY + float64(group.OffsetY)

	for _, objectGroup := range group.ObjectGroups {
		if err := r._renderObjectGroupOutlinesWithOpacity(objectGroup, options, opacity, offsetX, offsetY); err != nil {
			return err
		}
	}

	for _, nested := range group.Groups {
		if err := r._renderGroupOutlines(nested, options, opacity, offsetX, offsetY); err != nil {
			return err
		}
	}
	return nil
}

// RenderObjectGroupOutlines draws outlines for all objects in one object
// group on top of the current result. Hidden groups and hidden objects are
// skipped, and the group opacity is applied to the outlines.
func (r *Renderer) RenderObjectGroupOutlines(i int, options OutlineOptions) error {
	if i >= len(r.m.ObjectGroups) {
		return ErrOutOfBounds
	}

	return r._renderObjectGroupOutlines(r.m.ObjectGroups[i], options)
}

// RenderGroupObjectGroupOutlines draws outlines for all objects in an object
// group nested inside a group layer. Hidden groups and hidden objects are
// skipped.
func (r *Renderer) RenderGroupObjectGroupOutlines(groupID, objectGroupID int, options OutlineOptions) error {
	if groupID >= len(r.m.Groups) {
		return ErrOutOfBounds
	}

	group := r.m.Groups[groupID]
	if !group.Visible {
		return nil
	}

	if objectGroupID >= len(group.ObjectGroups) {
		return ErrOutOfBounds
	}

	return r._renderObjectGroupOutlinesWithOpacity(group.ObjectGroups[objectGroupID], options, float64(group.Opacity), float64(group.OffsetX), float64(group.OffsetY))
}

func (r *Renderer) _renderObjectGroupOutlines(objectGroup *tiled.ObjectGroup, options OutlineOptions) error {
	return r._renderObjectGroupOutlinesWithOpacity(objectGroup, options, 1, 0, 0)
}

// _renderObjectGroupOutlinesWithOpacity is the shared implementation. The
// inherited opacity comes from the enclosing group layers and multiplies the
// object group's own opacity; the inherited offsets come from the group layer.
func (r *Renderer) _renderObjectGroupOutlinesWithOpacity(objectGroup *tiled.ObjectGroup, options OutlineOptions, inheritedOpacity, inheritedOffsetX, inheritedOffsetY float64) error {
	if !objectGroup.Visible {
		return nil
	}

	opacity := float64(objectGroup.Opacity) * inheritedOpacity
	if opacity <= 0 {
		return nil
	}
	if opacity > 1 {
		opacity = 1
	}

	stroke := newOutlineStroke(options)
	offsetX := float64(objectGroup.OffsetX) + inheritedOffsetX
	offsetY := float64(objectGroup.OffsetY) + inheritedOffsetY
	for _, obj := range objectGroup.Objects {
		if !obj.Visible {
			continue
		}
		// Tile objects are drawn by RenderObjectGroup; outlining them would
		// change how gid objects look.
		if obj.GID != 0 {
			continue
		}
		r.outlineObject(obj, offsetX, offsetY, stroke, opacity)
	}
	return nil
}

// outlineStroke is the resolved style used while rasterizing one object group.
type outlineStroke struct {
	color     color.NRGBA
	halfWidth float64
}

func newOutlineStroke(options OutlineOptions) outlineStroke {
	c := color.NRGBA{R: 0xff, A: 0xff}
	if options.Color != nil {
		c = color.NRGBAModel.Convert(options.Color).(color.NRGBA)
	}

	width := options.LineWidth
	if width <= 0 || !finiteOutlineCoord(width) {
		width = 1
	}

	return outlineStroke{
		color:     c,
		halfWidth: width / 2,
	}
}

func (r *Renderer) outlineObject(obj *tiled.Object, offsetX, offsetY float64, stroke outlineStroke, opacity float64) {
	switch {
	case len(obj.Polygons) > 0 && obj.Polygons[0] != nil && obj.Polygons[0].Points != nil:
		r.outlineLocalPoints(obj, *obj.Polygons[0].Points, true, offsetX, offsetY, stroke, opacity)
	case len(obj.PolyLines) > 0 && obj.PolyLines[0] != nil && obj.PolyLines[0].Points != nil:
		r.outlineLocalPoints(obj, *obj.PolyLines[0].Points, false, offsetX, offsetY, stroke, opacity)
	case len(obj.Ellipses) > 0:
		// An ellipse fills the object rectangle and must not fall through to
		// the rectangle outline below.
		r.outlineEllipse(obj, offsetX, offsetY, stroke, opacity)
	case obj.Width > 0 && obj.Height > 0:
		// Rectangles use the object position as their top-left corner.
		rect := tiled.Points{
			{X: 0, Y: 0},
			{X: obj.Width, Y: 0},
			{X: obj.Width, Y: obj.Height},
			{X: 0, Y: obj.Height},
		}
		r.outlineLocalPoints(obj, rect, true, offsetX, offsetY, stroke, opacity)
	}
}

// outlineEllipse approximates the ellipse declared by the object's width and
// height with a closed polygon. The ellipse fills the object rectangle, so its
// local points are centered on half the size.
func (r *Renderer) outlineEllipse(obj *tiled.Object, offsetX, offsetY float64, stroke outlineStroke, opacity float64) {
	if obj.Width <= 0 || obj.Height <= 0 {
		return
	}

	const segments = 64

	rx := obj.Width / 2
	ry := obj.Height / 2
	points := make(tiled.Points, segments)
	slab := make([]tiled.Point, segments)
	for i := range points {
		angle := 2 * math.Pi * float64(i) / segments
		slab[i] = tiled.Point{
			X: rx + rx*math.Cos(angle),
			Y: ry + ry*math.Sin(angle),
		}
		points[i] = &slab[i]
	}

	r.outlineLocalPoints(obj, points, true, offsetX, offsetY, stroke, opacity)
}

// outlineLocalPoints transforms local object points into map space, projects
// them with the map orientation and strokes the resulting path. Closed paths
// connect the last point back to the first; open paths do not.
func (r *Renderer) outlineLocalPoints(obj *tiled.Object, points tiled.Points, closed bool, offsetX, offsetY float64, stroke outlineStroke, opacity float64) {
	if len(points) == 0 {
		return
	}

	// Skip nil entries entirely; a hole must not turn into a vertex at (0,0).
	world := make([][2]float64, 0, len(points))
	for _, p := range points {
		if p == nil {
			continue
		}

		// Rotation is clockwise in degrees and happens around the object
		// position, matching how Tiled rotates objects.
		x, y := rotateAroundOrigin(p.X, p.Y, obj.Rotation)
		x += obj.X + offsetX
		y += obj.Y + offsetY
		sx, sy := r.projectObjectPoint(x, y)
		world = append(world, [2]float64{sx, sy})
	}

	// A single point has no segment, and a zero length path draws nothing.
	if len(world) == 1 {
		return
	}

	segments := len(world) - 1
	if closed {
		segments = len(world)
	}

	for i := 0; i < segments; i++ {
		a := world[i]
		b := world[(i+1)%len(world)]
		r.drawOutlineSegment(a[0], a[1], b[0], b[1], stroke, opacity)
	}
}

func rotateAroundOrigin(x, y, rotation float64) (float64, float64) {
	if rotation == 0 {
		return x, y
	}

	sin, cos := math.Sincos(math.Pi * rotation / 180)
	return x*cos - y*sin, x*sin + y*cos
}

func (r *Renderer) projectObjectPoint(x, y float64) (float64, float64) {
	if projector, ok := r.engine.(objectProjector); ok {
		return projector.PixelToScreenCoords(x, y)
	}
	return x, y
}

// drawOutlineSegment rasterizes a round-capped line segment. Pixels are
// addressed by their integer center, so a boundary at x=2 colors pixel (2, y),
// and the stroke never touches pixels farther than halfWidth from the segment.
// Pixels outside the result image are skipped, which also bounds the work for
// objects that extend far off-canvas.
func (r *Renderer) drawOutlineSegment(x0, y0, x1, y1 float64, stroke outlineStroke, opacity float64) {
	if !finiteOutlineCoord(x0) || !finiteOutlineCoord(y0) || !finiteOutlineCoord(x1) || !finiteOutlineCoord(y1) {
		return
	}

	bounds := r.Result.Bounds()
	if bounds.Empty() {
		return
	}

	minX := math.Min(x0, x1) - stroke.halfWidth - 1
	maxX := math.Max(x0, x1) + stroke.halfWidth + 1
	minY := math.Min(y0, y1) - stroke.halfWidth - 1
	maxY := math.Max(y0, y1) + stroke.halfWidth + 1

	// Clamp before converting to int so off-canvas coordinates cannot create
	// huge loops.
	if minX < float64(bounds.Min.X) {
		minX = float64(bounds.Min.X)
	}
	if minY < float64(bounds.Min.Y) {
		minY = float64(bounds.Min.Y)
	}
	if maxX > float64(bounds.Max.X-1) {
		maxX = float64(bounds.Max.X - 1)
	}
	if maxY > float64(bounds.Max.Y-1) {
		maxY = float64(bounds.Max.Y - 1)
	}
	if minX > maxX || minY > maxY {
		return
	}

	startX := int(math.Floor(minX))
	endX := int(math.Ceil(maxX))
	startY := int(math.Floor(minY))
	endY := int(math.Ceil(maxY))

	dx := x1 - x0
	dy := y1 - y0
	lengthSquared := dx*dx + dy*dy

	for y := startY; y <= endY; y++ {
		for x := startX; x <= endX; x++ {
			px := float64(x)
			py := float64(y)

			var nearestX, nearestY float64
			if lengthSquared == 0 {
				nearestX, nearestY = x0, y0
			} else {
				t := ((px-x0)*dx + (py-y0)*dy) / lengthSquared
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
				nearestX = x0 + t*dx
				nearestY = y0 + t*dy
			}

			dist := math.Hypot(px-nearestX, py-nearestY)
			coverage := stroke.halfWidth + 0.5 - dist
			if coverage <= 0 {
				continue
			}
			if coverage > 1 {
				coverage = 1
			}

			r.blendOutlinePixel(x, y, stroke.color, coverage*opacity)
		}
	}
}

// blendOutlinePixel composites an NRGBA color over the result with straight
// alpha, scaled by coverage and the object group opacity.
func (r *Renderer) blendOutlinePixel(x, y int, c color.NRGBA, alpha float64) {
	if alpha <= 0 {
		return
	}

	index := r.Result.PixOffset(x, y)
	if index < 0 || index+3 >= len(r.Result.Pix) {
		return
	}

	sourceAlpha := float64(c.A) / 255 * alpha
	if sourceAlpha > 1 {
		sourceAlpha = 1
	}
	if sourceAlpha <= 0 {
		return
	}

	destAlpha := float64(r.Result.Pix[index+3]) / 255
	outAlpha := sourceAlpha + destAlpha*(1-sourceAlpha)
	if outAlpha <= 0 {
		r.Result.Pix[index+3] = 0
		return
	}

	channels := [3]uint8{c.R, c.G, c.B}
	for i, channel := range channels {
		source := float64(channel) / 255
		dest := float64(r.Result.Pix[index+i]) / 255
		blended := (source*sourceAlpha + dest*destAlpha*(1-sourceAlpha)) / outAlpha
		r.Result.Pix[index+i] = uint8(math.Round(blended * 255))
	}
	r.Result.Pix[index+3] = uint8(math.Round(outAlpha * 255))
}

func finiteOutlineCoord(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
