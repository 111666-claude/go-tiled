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

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loadCollisionMap(t *testing.T) *Map {
	t.Helper()
	m, err := LoadFile(filepath.Join(GetAssetsDirectory(), "test_collision.tmx"))
	require.NoError(t, err)
	require.NotNil(t, m)
	return m
}

func assertPoint(t *testing.T, expected, actual Point) {
	t.Helper()
	assert.InDelta(t, expected.X, actual.X, 1e-9, "point X mismatch")
	assert.InDelta(t, expected.Y, actual.Y, 1e-9, "point Y mismatch")
}

func TestGetCollisionShapesBasic(t *testing.T) {
	m := loadCollisionMap(t)

	shapes, err := m.Layers[0].GetCollisionShapes(0, 0)
	require.NoError(t, err)
	require.Len(t, shapes, 2)

	// Rectangle first, then polygon, in object definition order.
	assert.Equal(t, uint32(1), shapes[0].GID)
	assert.Equal(t, CollisionShapeRectangle, shapes[0].Type)
	require.Len(t, shapes[0].Points, 4)
	assertPoint(t, Point{X: 0, Y: 0}, shapes[0].Points[0])
	assertPoint(t, Point{X: 8, Y: 0}, shapes[0].Points[1])
	assertPoint(t, Point{X: 8, Y: 4}, shapes[0].Points[2])
	assertPoint(t, Point{X: 0, Y: 4}, shapes[0].Points[3])

	assert.Equal(t, uint32(1), shapes[1].GID)
	assert.Equal(t, CollisionShapePolygon, shapes[1].Type)
	require.Len(t, shapes[1].Points, 3)
	assertPoint(t, Point{X: 2, Y: 2}, shapes[1].Points[0])
	assertPoint(t, Point{X: 8, Y: 2}, shapes[1].Points[1])
	assertPoint(t, Point{X: 8, Y: 5}, shapes[1].Points[2])
}

// Spec: 16x16 tile, top-left 8x4 collision rectangle placed at cell (1,2)
// and flipped horizontally must end up at x=24..32, y=32..36.
func TestGetCollisionShapesHorizontalFlipSpec(t *testing.T) {
	m := loadCollisionMap(t)

	shapes, err := m.Layers[0].GetCollisionShapes(1, 2)
	require.NoError(t, err)
	require.Len(t, shapes, 2)

	rect := shapes[0]
	assert.Equal(t, CollisionShapeRectangle, rect.Type)
	assert.Equal(t, uint32(1), rect.GID)
	require.Len(t, rect.Points, 4)

	// Every corner must lie inside the expected world rectangle.
	for _, p := range rect.Points {
		assert.GreaterOrEqual(t, p.X, 24.0)
		assert.LessOrEqual(t, p.X, 32.0)
		assert.GreaterOrEqual(t, p.Y, 32.0)
		assert.LessOrEqual(t, p.Y, 36.0)
	}
	assertPoint(t, Point{X: 32, Y: 32}, rect.Points[0])
	assertPoint(t, Point{X: 24, Y: 32}, rect.Points[1])
	assertPoint(t, Point{X: 24, Y: 36}, rect.Points[2])
	assertPoint(t, Point{X: 32, Y: 36}, rect.Points[3])

	// Polygon must be mirrored as well.
	assertPoint(t, Point{X: 30, Y: 34}, shapes[1].Points[0])
	assertPoint(t, Point{X: 24, Y: 34}, shapes[1].Points[1])
	assertPoint(t, Point{X: 24, Y: 37}, shapes[1].Points[2])
}

func TestGetCollisionShapesVerticalFlip(t *testing.T) {
	m := loadCollisionMap(t)

	// Vertical + horizontal flip is at cell (2,1).
	shapes, err := m.Layers[0].GetCollisionShapes(2, 1)
	require.NoError(t, err)
	require.Len(t, shapes, 2)

	rect := shapes[0]
	assert.Equal(t, uint32(1), rect.GID)
	// Cell origin (32,16). Both flips rotate the rectangle corners by 180
	// degrees: local (0,0)->(16,16), (8,4)->(8,12).
	assertPoint(t, Point{X: 48, Y: 32}, rect.Points[0])
	assertPoint(t, Point{X: 40, Y: 32}, rect.Points[1])
	assertPoint(t, Point{X: 40, Y: 28}, rect.Points[2])
	assertPoint(t, Point{X: 48, Y: 28}, rect.Points[3])
}

func TestGetCollisionShapesDiagonalFlip(t *testing.T) {
	m := loadCollisionMap(t)

	// Diagonal-only flip is at cell (4,2), origin (64,32).
	shapes, err := m.Layers[0].GetCollisionShapes(4, 2)
	require.NoError(t, err)
	require.Len(t, shapes, 2)

	rect := shapes[0]
	assert.Equal(t, uint32(1), rect.GID)
	// Diagonal flip is a transpose (x,y) -> (y,x) within the 16x16 cell.
	assertPoint(t, Point{X: 64, Y: 32}, rect.Points[0])
	assertPoint(t, Point{X: 64, Y: 40}, rect.Points[1])
	assertPoint(t, Point{X: 68, Y: 40}, rect.Points[2])
	assertPoint(t, Point{X: 68, Y: 32}, rect.Points[3])

	assertPoint(t, Point{X: 66, Y: 34}, shapes[1].Points[0])
	assertPoint(t, Point{X: 66, Y: 40}, shapes[1].Points[1])
	assertPoint(t, Point{X: 69, Y: 40}, shapes[1].Points[2])
}

func TestGetCollisionShapesAllFlips(t *testing.T) {
	m := loadCollisionMap(t)

	// Diagonal + horizontal + vertical flip is at cell (3,2).
	shapes, err := m.Layers[0].GetCollisionShapes(3, 2)
	require.NoError(t, err)
	require.Len(t, shapes, 2)

	rect := shapes[0]
	// Diagonal + horizontal + vertical, cell origin (48,32):
	// (x,y) -> (16-y, 16-x) within the cell.
	assertPoint(t, Point{X: 64, Y: 48}, rect.Points[0])
	assertPoint(t, Point{X: 64, Y: 40}, rect.Points[1])
	assertPoint(t, Point{X: 60, Y: 40}, rect.Points[2])
	assertPoint(t, Point{X: 60, Y: 48}, rect.Points[3])

	// Polygon local points (2,2), (8,2), (8,5).
	assertPoint(t, Point{X: 62, Y: 46}, shapes[1].Points[0])
	assertPoint(t, Point{X: 62, Y: 40}, shapes[1].Points[1])
	assertPoint(t, Point{X: 59, Y: 40}, shapes[1].Points[2])
}

func TestGetCollisionShapesEmptyAndMissing(t *testing.T) {
	m := loadCollisionMap(t)
	layer := m.Layers[0]

	// Empty cell (GID 0).
	shapes, err := layer.GetCollisionShapes(1, 1)
	require.NoError(t, err)
	assert.NotNil(t, shapes)
	assert.Empty(t, shapes)

	// Tile without a <tile> element in the tileset (local ID 1), cell (2,4).
	shapes, err = layer.GetCollisionShapes(2, 4)
	require.NoError(t, err)
	assert.Empty(t, shapes)

	// Tile with an empty object group (local ID 2), cell (4,5).
	shapes, err = layer.GetCollisionShapes(4, 5)
	require.NoError(t, err)
	assert.Empty(t, shapes)
}

func TestGetCollisionShapesDifferentTileset(t *testing.T) {
	m := loadCollisionMap(t)

	// Cell (1,6) uses the second tileset (first GID 5), local tile ID 0.
	shapes, err := m.Layers[0].GetCollisionShapes(1, 6)
	require.NoError(t, err)
	require.Len(t, shapes, 1)
	assert.Equal(t, uint32(5), shapes[0].GID)
	assert.Equal(t, CollisionShapeRectangle, shapes[0].Type)
	assertPoint(t, Point{X: 16, Y: 96}, shapes[0].Points[0])
	assertPoint(t, Point{X: 24, Y: 96}, shapes[0].Points[1])
	assertPoint(t, Point{X: 24, Y: 100}, shapes[0].Points[2])
	assertPoint(t, Point{X: 16, Y: 100}, shapes[0].Points[3])
}

func TestGetCollisionShapesHiddenLayer(t *testing.T) {
	m := loadCollisionMap(t)

	// Hidden layers still expose collision shapes: visibility is a rendering
	// property and does not remove collision data in Tiled.
	require.Len(t, m.Layers, 3)
	assert.False(t, m.Layers[1].Visible)

	shapes, err := m.Layers[1].GetCollisionShapes(0, 0)
	require.NoError(t, err)
	require.Len(t, shapes, 2)
	assert.Equal(t, uint32(1), shapes[0].GID)
}

func TestGetCollisionShapesLayerOffset(t *testing.T) {
	m := loadCollisionMap(t)

	require.Equal(t, 3, m.Layers[2].OffsetX)
	require.Equal(t, 5, m.Layers[2].OffsetY)

	shapes, err := m.Layers[2].GetCollisionShapes(0, 0)
	require.NoError(t, err)
	require.Len(t, shapes, 2)

	rect := shapes[0]
	assertPoint(t, Point{X: 3, Y: 5}, rect.Points[0])
	assertPoint(t, Point{X: 11, Y: 5}, rect.Points[1])
	assertPoint(t, Point{X: 11, Y: 9}, rect.Points[2])
	assertPoint(t, Point{X: 3, Y: 9}, rect.Points[3])
}

func TestGetCollisionShapesInvalidPosition(t *testing.T) {
	m := loadCollisionMap(t)
	layer := m.Layers[0]

	for _, pos := range [][2]int{{-1, 0}, {0, -1}, {8, 0}, {0, 8}, {100, 100}} {
		shapes, err := layer.GetCollisionShapes(pos[0], pos[1])
		assert.ErrorIs(t, err, ErrInvalidTilePosition, "position %v", pos)
		assert.Nil(t, shapes)
	}
}

func TestGetCollisionShapesNonSquareTiles(t *testing.T) {
	m, err := LoadFile(filepath.Join(GetAssetsDirectory(), "test_collision_nonsquare.tmx"))
	require.NoError(t, err)

	layer := m.Layers[0]

	// No flip: 16x8 tile with an 8x4 rectangle at cell (0,0).
	shapes, err := layer.GetCollisionShapes(0, 0)
	require.NoError(t, err)
	require.Len(t, shapes, 1)
	assert.Equal(t, uint32(1), shapes[0].GID)
	assertPoint(t, Point{X: 0, Y: 0}, shapes[0].Points[0])
	assertPoint(t, Point{X: 8, Y: 0}, shapes[0].Points[1])
	assertPoint(t, Point{X: 8, Y: 4}, shapes[0].Points[2])
	assertPoint(t, Point{X: 0, Y: 4}, shapes[0].Points[3])

	// Diagonal flip on a non-square tile transposes coordinates and swaps
	// frame dimensions: (x,y) -> (y,x).
	shapes, err = layer.GetCollisionShapes(0, 1)
	require.NoError(t, err)
	require.Len(t, shapes, 1)
	assert.Equal(t, uint32(1), shapes[0].GID)
	assertPoint(t, Point{X: 0, Y: 8}, shapes[0].Points[0])
	assertPoint(t, Point{X: 0, Y: 16}, shapes[0].Points[1])
	assertPoint(t, Point{X: 4, Y: 16}, shapes[0].Points[2])
	assertPoint(t, Point{X: 4, Y: 8}, shapes[0].Points[3])
}

// snapshotCollisionData records every collision object definition in the map,
// so tests can prove the query does not mutate the loaded map.
func snapshotCollisionData(m *Map) []Point {
	var snapshot []Point
	for _, ts := range m.Tilesets {
		for _, tile := range ts.Tiles {
			for _, group := range tile.ObjectGroups {
				for _, object := range group.Objects {
					snapshot = append(snapshot,
						Point{X: object.X, Y: object.Y},
						Point{X: object.Width, Y: object.Height},
					)
					for _, polygon := range object.Polygons {
						if polygon.Points == nil {
							continue
						}
						for _, p := range *polygon.Points {
							snapshot = append(snapshot, *p)
						}
					}
				}
			}
		}
	}
	return snapshot
}

func TestGetCollisionShapesDoesNotModifyMap(t *testing.T) {
	m := loadCollisionMap(t)
	layer := m.Layers[0]

	before := snapshotCollisionData(m)

	if _, err := layer.GetCollisionShapes(1, 2); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Out-of-bounds positions return an error but must not mutate the map.
	if _, err := layer.GetCollisionShapes(-1, 0); !assert.ErrorIs(t, err, ErrInvalidTilePosition) {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := layer.GetCollisionShapes(0, 0); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	assert.Equal(t, before, snapshotCollisionData(m))
}

func TestGetCollisionShapesReturnsCopies(t *testing.T) {
	m := loadCollisionMap(t)

	shapes, err := m.Layers[0].GetCollisionShapes(0, 0)
	require.NoError(t, err)
	require.NotEmpty(t, shapes)

	// Mutating returned data must not affect the loaded map.
	original := shapes[0].Points[0]
	shapes[0].Points[0].X = 9999
	shapes[0].GID = 42

	again, err := m.Layers[0].GetCollisionShapes(0, 0)
	require.NoError(t, err)
	assertPoint(t, original, again[0].Points[0])
	assert.Equal(t, uint32(1), again[0].GID)
}
