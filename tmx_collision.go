/*
Copyright (c) 2026 Lauris Bukšis-Haberkorns <lauris@nix.lv> and contributors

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

package tiled

import "errors"

// ErrInvalidTilePosition is returned when the requested tile coordinates are
// outside of the map bounds.
var ErrInvalidTilePosition = errors.New("tiled: invalid tile position")

// CollisionShapeType describes the kind of a tile collision shape.
type CollisionShapeType string

const (
	// CollisionShapeRectangle is a rectangular collision shape. Its Points
	// contain the four rectangle corners in world coordinates (top-left,
	// top-right, bottom-right, bottom-left).
	CollisionShapeRectangle CollisionShapeType = "rectangle"
	// CollisionShapePolygon is a polygon collision shape. Its Points contain
	// the polygon vertices in world coordinates.
	CollisionShapePolygon CollisionShapeType = "polygon"
)

// CollisionShape is a single collision shape embedded in a tile, transformed
// into the map's world coordinate space.
type CollisionShape struct {
	// GID is the global tile ID (without any flip flags) of the tile the
	// collision shape originates from.
	GID uint32
	// Type is the kind of the collision shape, either rectangle or polygon.
	Type CollisionShapeType
	// Points are the shape vertices in map world pixel coordinates. For
	// rectangles the four corners are returned, for polygons the original
	// vertices. The slice is freshly allocated and never references the
	// underlying map data.
	Points []Point
}

// GetCollisionShapes returns the collision shapes embedded in the tile placed
// at cell (x, y) of the tile layer, transformed into world pixel coordinates.
//
// The tile's horizontal, vertical and diagonal flips and the layer rendering
// offset (OffsetX, OffsetY) are applied. Rectangle and polygon objects are
// supported; ellipses, polylines, text and tile objects, as well as hidden
// objects, are ignored. Collision objects on hidden layers are still returned,
// because layer visibility does not affect collision data in Tiled.
//
// An empty (non-nil) slice without an error is returned for empty cells,
// tiles without collision shapes or tiles from tilesets that define no tile
// data. ErrInvalidTilePosition is returned when (x, y) is outside of the map
// bounds. The loaded map is never modified.
func (l *Layer) GetCollisionShapes(x, y int) ([]*CollisionShape, error) {
	if l == nil || l._map == nil {
		return nil, ErrInvalidTilePosition
	}
	if x < 0 || y < 0 || x >= l._map.Width || y >= l._map.Height {
		return nil, ErrInvalidTilePosition
	}

	index := y*l._map.Width + x
	if index < 0 || index >= len(l.Tiles) {
		return []*CollisionShape{}, nil
	}

	tile := l.Tiles[index]
	if tile == nil || tile.Nil || tile.Tileset == nil {
		return []*CollisionShape{}, nil
	}

	// A tileset only stores <tile> entries for tiles that carry extra data
	// (such as a collision object group); ordinary tiles are absent.
	tsTile, err := tile.Tileset.GetTilesetTile(tile.ID)
	if err != nil || tsTile == nil {
		return []*CollisionShape{}, nil
	}

	// Cell top-left corner in world coordinates, including layer offset.
	originX := float64(l.OffsetX + x*l._map.TileWidth)
	originY := float64(l.OffsetY + y*l._map.TileHeight)

	// Flip frame dimensions in tile-local space; the diagonal flip swaps them.
	frameWidth := float64(tile.Tileset.TileWidth)
	frameHeight := float64(tile.Tileset.TileHeight)

	gid := tile.Tileset.FirstGID + tile.ID

	shapes := make([]*CollisionShape, 0)
	for _, group := range tsTile.ObjectGroups {
		for _, object := range group.Objects {
			if !object.Visible {
				continue
			}

			var shapeType CollisionShapeType
			var localPoints []Point
			switch {
			case len(object.Polygons) > 0 && object.Polygons[0].Points != nil:
				points := *object.Polygons[0].Points
				if len(points) == 0 {
					continue
				}
				shapeType = CollisionShapePolygon
				localPoints = make([]Point, 0, len(points))
				for _, p := range points {
					// Polygon points are relative to the object position.
					localPoints = append(localPoints, Point{
						X: object.X + p.X,
						Y: object.Y + p.Y,
					})
				}
			case len(object.Polygons) == 0 && len(object.PolyLines) == 0 &&
				len(object.Ellipses) == 0 && object.Text == nil && object.GID == 0:
				// Plain rectangle object.
				shapeType = CollisionShapeRectangle
				localPoints = []Point{
					{X: object.X, Y: object.Y},
					{X: object.X + object.Width, Y: object.Y},
					{X: object.X + object.Width, Y: object.Y + object.Height},
					{X: object.X, Y: object.Y + object.Height},
				}
			default:
				// Ellipse, polyline, text and tile objects are not supported.
				continue
			}

			shape := &CollisionShape{
				GID:    gid,
				Type:   shapeType,
				Points: make([]Point, 0, len(localPoints)),
			}
			for _, p := range localPoints {
				shape.Points = append(shape.Points, transformTilePoint(tile, p, frameWidth, frameHeight, originX, originY))
			}
			shapes = append(shapes, shape)
		}
	}

	return shapes, nil
}

// transformTilePoint applies the tile flips to a point given in tile-local
// pixel coordinates and translates it into world coordinates. The flip order
// matches the renderer: diagonal flip first (a transpose, equivalent to
// rotate 270 followed by a horizontal flip), then horizontal and vertical
// flips.
func transformTilePoint(tile *LayerTile, p Point, frameWidth, frameHeight, originX, originY float64) Point {
	fx, fy := p.X, p.Y
	width, height := frameWidth, frameHeight

	if tile.DiagonalFlip {
		// Transpose across the main diagonal; the frame dimensions swap.
		fx, fy = fy, fx
		width, height = height, width
	}
	if tile.HorizontalFlip {
		fx = width - fx
	}
	if tile.VerticalFlip {
		fy = height - fy
	}

	return Point{
		X: originX + fx,
		Y: originY + fy,
	}
}
