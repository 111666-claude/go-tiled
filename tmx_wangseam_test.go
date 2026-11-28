package tiled

import (
	"errors"
	"image"
	"image/color"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/disintegration/imaging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newWangSeamTestMap builds a minimal orthogonal map with a single tileset,
// a Wang set with three colors and an all-empty layer.
func newWangSeamTestMap(t *testing.T, width, height int) (*Map, *Tileset, *WangSet, *Layer) {
	t.Helper()

	set := &WangSet{Name: "seams"}
	for _, name := range []string{"rock", "grass", "water"} {
		set.WangColors = append(set.WangColors, &WangColor{Name: name})
	}

	tileset := &Tileset{Name: "tiles", WangSets: WangSets{set}}
	m := &Map{
		Orientation: "orthogonal",
		Width:       width,
		Height:      height,
		Tilesets:    []*Tileset{tileset},
	}
	layer := &Layer{ID: 3, Name: "seams", Tiles: make([]*LayerTile, width*height)}
	for i := range layer.Tiles {
		layer.Tiles[i] = NilLayerTile
	}

	return m, tileset, set, layer
}

// addWangSeamTile registers a wangtile on the set. The values are given in
// Wang ID order: top, top-right, right, bottom-right, bottom, bottom-left,
// left, top-left.
func addWangSeamTile(t *testing.T, set *WangSet, tileID uint32, values [8]int) {
	t.Helper()

	parts := make([]string, len(values))
	for i, value := range values {
		parts[i] = strconv.Itoa(value)
	}
	set.WangTiles = append(set.WangTiles, &WangTile{TileID: tileID, WangID: strings.Join(parts, ",")})
}

func putWangSeamTile(m *Map, tileset *Tileset, layer *Layer, x, y int, tileID uint32, h, v, d bool) {
	layer.Tiles[y*m.Width+x] = &LayerTile{
		ID:             tileID,
		Tileset:        tileset,
		HorizontalFlip: h,
		VerticalFlip:   v,
		DiagonalFlip:   d,
	}
}

func requireWangSeams(t *testing.T, m *Map, layer *Layer, set *WangSet) *WangSeamReport {
	t.Helper()

	report, err := m.CheckWangSeams(layer, set)
	require.NoError(t, err)
	require.NotNil(t, report)
	return report
}

// TestCheckWangSeamsEdgeConflict is the fixed two-cell case: the left tile's
// right edge is color 1, the right tile's left edge is color 2.
func TestCheckWangSeamsEdgeConflict(t *testing.T) {
	m, tileset, set, layer := newWangSeamTestMap(t, 2, 1)
	addWangSeamTile(t, set, 0, [8]int{0, 0, 1, 0, 0, 0, 0, 0}) // right = 1
	addWangSeamTile(t, set, 1, [8]int{0, 0, 0, 0, 0, 0, 2, 0}) // left = 2
	addWangSeamTile(t, set, 2, [8]int{0, 0, 0, 0, 0, 0, 1, 0}) // left = 1

	putWangSeamTile(m, tileset, layer, 0, 0, 0, false, false, false)
	putWangSeamTile(m, tileset, layer, 1, 0, 1, false, false, false)

	report := requireWangSeams(t, m, layer, set)

	require.Len(t, report.Conflicts, 1, "one mismatching edge should be reported")
	conflict := report.Conflicts[0]
	assert.True(t, report.HasConflicts())
	assert.Equal(t, WangSeamEdge, conflict.Kind)
	assert.Equal(t, WangSeamRight, conflict.Direction)

	assert.Equal(t, 0, conflict.A.X)
	assert.Equal(t, 0, conflict.A.Y)
	assert.Equal(t, Right, conflict.A.Position)
	assert.Equal(t, 1, conflict.A.ColorID)
	assert.Equal(t, "rock", conflict.A.Color.Name)
	assert.Equal(t, uint32(0), conflict.A.Tile.TileID)

	assert.Equal(t, 1, conflict.B.X)
	assert.Equal(t, 0, conflict.B.Y)
	assert.Equal(t, Left, conflict.B.Position)
	assert.Equal(t, 2, conflict.B.ColorID)
	assert.Equal(t, "grass", conflict.B.Color.Name)
	assert.Equal(t, uint32(1), conflict.B.Tile.TileID)

	assert.Empty(t, report.Issues)
	assert.Equal(t, WangSeamStats{
		Cells:                 2,
		EdgeSeams:             1,
		EdgeSeamsChecked:      1,
		CornerVertices:        2,
		CornerVerticesSkipped: 2,
	}, report.Stats)

	// Changing the right tile to the same color eliminates the conflict.
	putWangSeamTile(m, tileset, layer, 1, 0, 2, false, false, false)

	report = requireWangSeams(t, m, layer, set)
	assert.Empty(t, report.Conflicts)
	assert.False(t, report.HasConflicts())
	assert.Equal(t, 1, report.Stats.EdgeSeamsChecked)
}

// TestCheckWangSeamsCornerConflict covers corners sharing a vertex.
func TestCheckWangSeamsCornerConflict(t *testing.T) {
	m, tileset, set, layer := newWangSeamTestMap(t, 2, 1)
	// Both top corners are undefined; only the shared bottom vertex differs.
	addWangSeamTile(t, set, 0, [8]int{0, 0, 0, 1, 0, 0, 0, 0}) // bottom-right = 1
	addWangSeamTile(t, set, 1, [8]int{0, 0, 0, 0, 0, 2, 0, 0}) // bottom-left = 2
	addWangSeamTile(t, set, 2, [8]int{0, 0, 0, 0, 0, 1, 0, 0}) // bottom-left = 1

	putWangSeamTile(m, tileset, layer, 0, 0, 0, false, false, false)
	putWangSeamTile(m, tileset, layer, 1, 0, 1, false, false, false)

	report := requireWangSeams(t, m, layer, set)

	require.Len(t, report.Conflicts, 1)
	conflict := report.Conflicts[0]
	assert.Equal(t, WangSeamCorner, conflict.Kind)
	assert.Equal(t, WangSeamRight, conflict.Direction)
	assert.Equal(t, BottomRight, conflict.A.Position)
	assert.Equal(t, 1, conflict.A.ColorID)
	assert.Equal(t, BottomLeft, conflict.B.Position)
	assert.Equal(t, 2, conflict.B.ColorID)
	assert.Equal(t, 0, report.Stats.EdgeSeamsChecked, "edge colors are undefined and must be skipped")
	assert.Equal(t, 1, report.Stats.CornerVerticesChecked)
	assert.Equal(t, 1, report.Stats.CornerVerticesSkipped)

	putWangSeamTile(m, tileset, layer, 1, 0, 2, false, false, false)

	report = requireWangSeams(t, m, layer, set)
	assert.Empty(t, report.Conflicts)
	assert.Equal(t, 1, report.Stats.CornerVerticesChecked)
}

// TestCheckWangSeamsHorizontalFlip shows that a horizontal flip swaps which
// Wang ID values are visible on the left and right edges.
func TestCheckWangSeamsHorizontalFlip(t *testing.T) {
	m, tileset, set, layer := newWangSeamTestMap(t, 2, 1)
	// Original: right = 1, left = 2.
	addWangSeamTile(t, set, 0, [8]int{0, 0, 1, 0, 0, 0, 2, 0})
	addWangSeamTile(t, set, 1, [8]int{0, 0, 0, 0, 0, 0, 1, 0}) // left = 1

	putWangSeamTile(m, tileset, layer, 0, 0, 0, false, false, false)
	putWangSeamTile(m, tileset, layer, 1, 0, 1, false, false, false)

	report := requireWangSeams(t, m, layer, set)
	assert.Empty(t, report.Conflicts, "unflipped right edge is color 1 and matches")

	// Flipping the left tile horizontally makes its visible right edge color 2.
	putWangSeamTile(m, tileset, layer, 0, 0, 0, true, false, false)

	report = requireWangSeams(t, m, layer, set)
	require.Len(t, report.Conflicts, 1, "a check that ignores flips would miss this seam")
	conflict := report.Conflicts[0]
	assert.Equal(t, 2, conflict.A.ColorID)
	assert.True(t, conflict.A.Tile.HorizontalFlip)
	assert.False(t, conflict.A.Tile.VerticalFlip)
	assert.False(t, conflict.A.Tile.DiagonalFlip)
}

// TestCheckWangSeamsVerticalFlip covers the top/bottom edges.
func TestCheckWangSeamsVerticalFlip(t *testing.T) {
	m, tileset, set, layer := newWangSeamTestMap(t, 1, 2)
	// Original: top = 2, bottom = 1.
	addWangSeamTile(t, set, 0, [8]int{2, 0, 0, 0, 1, 0, 0, 0})
	addWangSeamTile(t, set, 1, [8]int{1, 0, 0, 0, 0, 0, 0, 0}) // top = 1

	putWangSeamTile(m, tileset, layer, 0, 0, 0, false, false, false)
	putWangSeamTile(m, tileset, layer, 0, 1, 1, false, false, false)

	report := requireWangSeams(t, m, layer, set)
	assert.Empty(t, report.Conflicts)

	// Flipping the upper tile vertically exposes its original top edge (color 2)
	// at the bottom of the cell.
	putWangSeamTile(m, tileset, layer, 0, 0, 0, false, true, false)

	report = requireWangSeams(t, m, layer, set)
	require.Len(t, report.Conflicts, 1)
	conflict := report.Conflicts[0]
	assert.Equal(t, WangSeamDown, conflict.Direction)
	assert.Equal(t, Bottom, conflict.A.Position)
	assert.Equal(t, Top, conflict.B.Position)
	assert.Equal(t, 2, conflict.A.ColorID)
	assert.True(t, conflict.A.Tile.VerticalFlip)
}

// TestCheckWangSeamsDiagonalFlip covers the diagonal x/y axis swap.
func TestCheckWangSeamsDiagonalFlip(t *testing.T) {
	m, tileset, set, layer := newWangSeamTestMap(t, 2, 1)
	// Original: right = 1, bottom = 2. A diagonal flip moves bottom to right.
	addWangSeamTile(t, set, 0, [8]int{0, 0, 1, 0, 2, 0, 0, 0})
	addWangSeamTile(t, set, 1, [8]int{0, 0, 0, 0, 0, 0, 1, 0}) // left = 1

	putWangSeamTile(m, tileset, layer, 0, 0, 0, false, false, false)
	putWangSeamTile(m, tileset, layer, 1, 0, 1, false, false, false)

	report := requireWangSeams(t, m, layer, set)
	assert.Empty(t, report.Conflicts)

	putWangSeamTile(m, tileset, layer, 0, 0, 0, false, false, true)

	report = requireWangSeams(t, m, layer, set)
	require.Len(t, report.Conflicts, 1, "the visible right edge should read the original bottom color")
	conflict := report.Conflicts[0]
	assert.Equal(t, 2, conflict.A.ColorID)
	assert.True(t, conflict.A.Tile.DiagonalFlip)
}

// TestCheckWangSeamsDiagonalCornerFlip covers a diagonal flip on a corner.
func TestCheckWangSeamsDiagonalCornerFlip(t *testing.T) {
	m, tileset, set, layer := newWangSeamTestMap(t, 2, 1)
	// Original: bottom-right and bottom-left are color 2. A diagonal flip
	// leaves bottom-right in place but moves top-right to bottom-left.
	addWangSeamTile(t, set, 0, [8]int{0, 0, 0, 2, 0, 2, 0, 0})
	addWangSeamTile(t, set, 1, [8]int{0, 0, 0, 0, 0, 2, 0, 1}) // bottom-left = 2, top-left = 1

	putWangSeamTile(m, tileset, layer, 0, 0, 0, false, false, false)
	putWangSeamTile(m, tileset, layer, 1, 0, 1, false, false, false)

	report := requireWangSeams(t, m, layer, set)
	assert.Empty(t, report.Conflicts, "bottom corners agree and the top corners are undefined")

	putWangSeamTile(m, tileset, layer, 0, 0, 0, false, false, true)

	report = requireWangSeams(t, m, layer, set)
	require.Len(t, report.Conflicts, 1)
	conflict := report.Conflicts[0]
	assert.Equal(t, WangSeamCorner, conflict.Kind)
	assert.Equal(t, TopRight, conflict.A.Position)
	assert.Equal(t, 2, conflict.A.ColorID)
	assert.Equal(t, 1, conflict.B.ColorID)
	assert.True(t, conflict.A.Tile.DiagonalFlip)
}

// TestCheckWangSeamsHorizontalCornerFlip covers a horizontal flip on a corner.
func TestCheckWangSeamsHorizontalCornerFlip(t *testing.T) {
	m, tileset, set, layer := newWangSeamTestMap(t, 2, 1)
	// Original corners: top-left = 1, top-right = 1, bottom-left = 1,
	// bottom-right = 2.
	addWangSeamTile(t, set, 0, [8]int{0, 1, 0, 2, 0, 1, 0, 1})
	addWangSeamTile(t, set, 1, [8]int{0, 0, 0, 0, 0, 2, 0, 1}) // bottom-left = 2, top-left = 1

	putWangSeamTile(m, tileset, layer, 0, 0, 0, false, false, false)
	putWangSeamTile(m, tileset, layer, 1, 0, 1, false, false, false)

	report := requireWangSeams(t, m, layer, set)
	assert.Empty(t, report.Conflicts)

	putWangSeamTile(m, tileset, layer, 0, 0, 0, true, false, false)

	report = requireWangSeams(t, m, layer, set)
	require.Len(t, report.Conflicts, 1)
	conflict := report.Conflicts[0]
	assert.Equal(t, WangSeamCorner, conflict.Kind)
	assert.Equal(t, BottomRight, conflict.A.Position)
	assert.Equal(t, 1, conflict.A.ColorID)
	assert.Equal(t, 2, conflict.B.ColorID)
}

// TestWangSeamFlipMappingMatchesRenderedImage verifies the inverse transform
// used by the checker against the actual pixel layout produced by the same
// imaging calls the renderer uses: diagonal first, then horizontal, then
// vertical.
func TestWangSeamFlipMappingMatchesRenderedImage(t *testing.T) {
	idAt := func(coord [2]int) int {
		for position, candidate := range wangPositionCoords {
			if candidate == coord {
				return position + 1 // 1-based; 0 means "not a Wang position"
			}
		}
		return 0
	}

	for mask := 0; mask < 8; mask++ {
		h := mask&1 != 0
		v := mask&2 != 0
		d := mask&4 != 0

		src := image.NewNRGBA(image.Rect(0, 0, 3, 3))
		for position, coord := range wangPositionCoords {
			src.Set(coord[0], coord[1], color.NRGBA{R: uint8(position+1) * 10, A: 255})
		}

		var rendered image.Image = src
		if d {
			rendered = imaging.FlipH(imaging.Rotate270(rendered))
		}
		if h {
			rendered = imaging.FlipH(rendered)
		}
		if v {
			rendered = imaging.FlipV(rendered)
		}

		tile := &LayerTile{HorizontalFlip: h, VerticalFlip: v, DiagonalFlip: d}
		for displayed := WangPosition(0); int(displayed) < wangIDLength; displayed++ {
			coord := wangPositionCoords[displayed]
			pixel := color.NRGBAModel.Convert(rendered.At(coord[0], coord[1])).(color.NRGBA)
			renderedID := int(pixel.R) / 10

			original := wangOriginalPosition(tile, displayed)
			want := idAt(wangPositionCoords[original])

			assert.Equal(t, want, renderedID,
				"mask h=%v v=%v d=%v displayed %s", h, v, d, displayed)
		}
	}
}

// TestCheckWangSeamsFourCellCorner checks a vertex shared by four cells where
// three corners agree and the fourth differs.
func TestCheckWangSeamsFourCellCorner(t *testing.T) {
	m, tileset, set, layer := newWangSeamTestMap(t, 2, 2)
	// The shared vertex is the bottom-right of (0,0), bottom-left of (1,0),
	// top-right of (0,1) and top-left of (1,1).
	addWangSeamTile(t, set, 0, [8]int{0, 0, 0, 1, 0, 0, 0, 0}) // bottom-right = 1
	addWangSeamTile(t, set, 1, [8]int{0, 0, 0, 0, 0, 1, 0, 0}) // bottom-left = 1
	addWangSeamTile(t, set, 2, [8]int{0, 1, 0, 0, 0, 0, 0, 0}) // top-right = 1
	addWangSeamTile(t, set, 3, [8]int{0, 0, 0, 0, 0, 0, 0, 3}) // top-left = 3

	putWangSeamTile(m, tileset, layer, 0, 0, 0, false, false, false)
	putWangSeamTile(m, tileset, layer, 1, 0, 1, false, false, false)
	putWangSeamTile(m, tileset, layer, 0, 1, 2, false, false, false)
	putWangSeamTile(m, tileset, layer, 1, 1, 3, false, false, false)

	report := requireWangSeams(t, m, layer, set)

	require.Len(t, report.Conflicts, 1, "one vertex should yield exactly one conflict")
	conflict := report.Conflicts[0]
	assert.Equal(t, WangSeamCorner, conflict.Kind)
	assert.Equal(t, WangSeamDownRight, conflict.Direction)
	assert.Equal(t, BottomRight, conflict.A.Position)
	assert.Equal(t, 0, conflict.A.X)
	assert.Equal(t, 0, conflict.A.Y)
	assert.Equal(t, 1, conflict.A.ColorID)
	assert.Equal(t, TopLeft, conflict.B.Position)
	assert.Equal(t, 1, conflict.B.X)
	assert.Equal(t, 1, conflict.B.Y)
	assert.Equal(t, 3, conflict.B.ColorID)

	// Fixing the fourth corner removes the conflict.
	putWangSeamTile(m, tileset, layer, 1, 1, 0, false, false, false)
	report = requireWangSeams(t, m, layer, set)
	assert.Empty(t, report.Conflicts)
}

// TestWangSeamStringFormats keeps the human-readable output stable, since it is
// what CI logs and the example depend on.
func TestWangSeamStringFormats(t *testing.T) {
	conflict := WangSeamConflict{
		Kind:      WangSeamEdge,
		Direction: WangSeamRight,
		A:         WangSeamCell{X: 1, Y: 2, Position: Right, ColorID: 3},
		B:         WangSeamCell{X: 2, Y: 2, Position: Left, ColorID: 1},
	}
	assert.Equal(t, "edge right: (1,2) right color 3 vs (2,2) left color 1", conflict.String())

	issue := WangSeamIssue{X: 4, Y: 5, TileID: 7, Reason: WangSeamUnknownTile, Detail: "no wangtile"}
	assert.Equal(t, "(4,5) tile 7: unknown-tile: no wangtile", issue.String())

	assert.Equal(t, "top-left", TopLeft.String())
	assert.Equal(t, "WangPosition(99)", WangPosition(99).String())
}

// TestCheckWangSeamsSortOrder makes sure conflicts are reordered by cell
// coordinates even when the discovery order differs.
func TestCheckWangSeamsSortOrder(t *testing.T) {
	// 2x2 map, corners only. Vertex (1,1) is discovered first and reports a
	// conflict starting at cell (0,1); vertex (2,1) is discovered second and
	// reports one starting at cell (1,0), which sorts first.
	m, tileset, set, layer := newWangSeamTestMap(t, 2, 2)
	addWangSeamTile(t, set, 0, [8]int{0, 0, 0, 0, 0, 0, 0, 0})
	addWangSeamTile(t, set, 1, [8]int{0, 0, 0, 1, 0, 0, 0, 0}) // bottom-right = 1
	addWangSeamTile(t, set, 2, [8]int{0, 2, 0, 0, 0, 0, 0, 0}) // top-right = 2
	addWangSeamTile(t, set, 3, [8]int{0, 2, 0, 0, 0, 0, 0, 3}) // top-right = 2, top-left = 3

	putWangSeamTile(m, tileset, layer, 0, 0, 0, false, false, false)
	putWangSeamTile(m, tileset, layer, 1, 0, 1, false, false, false)
	putWangSeamTile(m, tileset, layer, 0, 1, 2, false, false, false)
	putWangSeamTile(m, tileset, layer, 1, 1, 3, false, false, false)

	report := requireWangSeams(t, m, layer, set)
	require.Len(t, report.Conflicts, 2)

	assert.Equal(t, 1, report.Conflicts[0].A.X)
	assert.Equal(t, 0, report.Conflicts[0].A.Y)
	assert.Equal(t, BottomRight, report.Conflicts[0].A.Position)
	assert.Equal(t, 1, report.Conflicts[0].A.ColorID)

	assert.Equal(t, 0, report.Conflicts[1].A.X)
	assert.Equal(t, 1, report.Conflicts[1].A.Y)
	assert.Equal(t, TopRight, report.Conflicts[1].A.Position)
	assert.Equal(t, 2, report.Conflicts[1].A.ColorID)
}

// TestGetWangColorsBadColorIndex ensures bad data returns an error instead of
// panicking on an out-of-range color index.
func TestGetWangColorsBadColorIndex(t *testing.T) {
	set := &WangSet{
		WangColors: []*WangColor{{Name: "rock"}},
		WangTiles:  []*WangTile{{TileID: 1, WangID: "0,0,5,0,0,0,0,0"}},
	}

	_, err := set.GetWangColors(1)
	assert.Error(t, err)
}

// TestCheckWangSeamsEmptyAndUndefinedColors ensures empty cells and unset
// colors are skipped instead of reported as conflicts.
func TestCheckWangSeamsEmptyAndUndefinedColors(t *testing.T) {
	m, tileset, set, layer := newWangSeamTestMap(t, 2, 2)
	addWangSeamTile(t, set, 0, [8]int{0, 0, 0, 0, 0, 0, 1, 0}) // left only
	addWangSeamTile(t, set, 1, [8]int{0, 0, 0, 0, 0, 0, 2, 0}) // left only

	// (0,0) and (1,0) have no right edge defined, so their shared seam is
	// skipped. The bottom row is empty.
	putWangSeamTile(m, tileset, layer, 0, 0, 0, false, false, false)
	putWangSeamTile(m, tileset, layer, 1, 0, 1, false, false, false)

	report := requireWangSeams(t, m, layer, set)

	assert.Empty(t, report.Conflicts)
	assert.Empty(t, report.Issues)
	assert.Equal(t, 2, report.Stats.EmptyCells)
	assert.Equal(t, 4, report.Stats.EdgeSeams)
	assert.Equal(t, 0, report.Stats.EdgeSeamsChecked)
	assert.Equal(t, 4, report.Stats.EdgeSeamsSkipped)
}

// TestCheckWangSeamsMapBoundary ensures cells on the border are only compared
// with cells that actually exist.
func TestCheckWangSeamsMapBoundary(t *testing.T) {
	m, tileset, set, layer := newWangSeamTestMap(t, 1, 1)
	addWangSeamTile(t, set, 0, [8]int{1, 1, 1, 1, 1, 1, 1, 1})
	putWangSeamTile(m, tileset, layer, 0, 0, 0, false, false, false)

	report := requireWangSeams(t, m, layer, set)

	assert.Empty(t, report.Conflicts)
	assert.Equal(t, 0, report.Stats.EdgeSeams)
	assert.Equal(t, 0, report.Stats.CornerVertices, "a single-cell map has no shared vertex")
}

// TestCheckWangSeamsIssues covers tiles that cannot participate in the check.
func TestCheckWangSeamsIssues(t *testing.T) {
	m, tileset, set, layer := newWangSeamTestMap(t, 6, 1)

	other := &Tileset{Name: "other"}
	m.Tilesets = append(m.Tilesets, other)

	addWangSeamTile(t, set, 10, [8]int{1, 0, 0, 0, 0, 0, 0, 0})
	// Malformed Wang IDs: too few values, non-numeric, out of range.
	set.WangTiles = append(set.WangTiles,
		&WangTile{TileID: 20, WangID: "0,0,1"},
		&WangTile{TileID: 21, WangID: "0,0,x,0,0,0,0,0"},
		&WangTile{TileID: 22, WangID: "4,0,0,0,0,0,0,0"},
	)

	layer.Tiles[0] = &LayerTile{ID: 7}                                // no tileset
	putWangSeamTile(m, other, layer, 1, 0, 0, false, false, false)    // foreign tileset
	putWangSeamTile(m, tileset, layer, 2, 0, 99, false, false, false) // not in the set
	putWangSeamTile(m, tileset, layer, 3, 0, 20, false, false, false) // too few values
	putWangSeamTile(m, tileset, layer, 4, 0, 21, false, false, false) // non-numeric
	putWangSeamTile(m, tileset, layer, 5, 0, 22, false, false, false) // color out of range

	report := requireWangSeams(t, m, layer, set)

	assert.Empty(t, report.Conflicts)
	require.Len(t, report.Issues, 6)

	reasons := make([]WangSeamIssueReason, len(report.Issues))
	for i, issue := range report.Issues {
		reasons[i] = issue.Reason
		assert.Equal(t, i, issue.X, "issues should be sorted by coordinate")
		assert.Equal(t, 0, issue.Y)
	}
	assert.Equal(t, []WangSeamIssueReason{
		WangSeamNoTileset,
		WangSeamForeignTileset,
		WangSeamUnknownTile,
		WangSeamBadWangID,
		WangSeamBadWangID,
		WangSeamBadWangID,
	}, reasons)

	assert.Equal(t, 6, report.Stats.UnusableCells)
	assert.Equal(t, 0, report.Stats.EdgeSeamsChecked)
	assert.Equal(t, 5, report.Stats.EdgeSeamsSkipped)
	assert.Contains(t, report.Issues[1].Detail, "other")
	assert.Contains(t, report.Issues[3].Detail, "values")
}

// TestCheckWangSeamsRejectsInvalidInput covers argument validation.
func TestCheckWangSeamsRejectsInvalidInput(t *testing.T) {
	m, _, set, layer := newWangSeamTestMap(t, 2, 1)

	var nilMap *Map
	_, err := nilMap.CheckWangSeams(layer, set)
	assert.True(t, errors.Is(err, ErrWangSeamNilArgument))

	_, err = m.CheckWangSeams(nil, set)
	assert.True(t, errors.Is(err, ErrWangSeamNilArgument))

	_, err = m.CheckWangSeams(layer, nil)
	assert.True(t, errors.Is(err, ErrWangSeamNilArgument))

	notOrthogonal := *m
	notOrthogonal.Orientation = "isometric"
	_, err = notOrthogonal.CheckWangSeams(layer, set)
	assert.True(t, errors.Is(err, ErrWangSeamUnsupportedOrientation))

	tooFew := *m
	tooFew.Height = 2
	_, err = tooFew.CheckWangSeams(layer, set)
	assert.True(t, errors.Is(err, ErrWangSeamLayerSizeMismatch))

	foreign := &WangSet{Name: "elsewhere"}
	_, err = m.CheckWangSeams(layer, foreign)
	assert.True(t, errors.Is(err, ErrWangSeamSetNotInMap))
}

// TestCheckWangSeamsDoesNotMutate makes sure the checker is read-only.
func TestCheckWangSeamsDoesNotMutate(t *testing.T) {
	m, tileset, set, layer := newWangSeamTestMap(t, 2, 1)
	addWangSeamTile(t, set, 0, [8]int{0, 0, 1, 0, 0, 0, 1, 0}) // right = 1, left = 1
	addWangSeamTile(t, set, 1, [8]int{2, 0, 0, 0, 0, 0, 2, 0}) // top = 2, left = 2
	putWangSeamTile(m, tileset, layer, 0, 0, 0, true, false, false)
	putWangSeamTile(m, tileset, layer, 1, 0, 1, false, true, true)

	wantWangTiles := make([]WangTile, len(set.WangTiles))
	for i, wangTile := range set.WangTiles {
		wantWangTiles[i] = *wangTile
	}
	wantTiles := make([]LayerTile, len(layer.Tiles))
	for i, tile := range layer.Tiles {
		wantTiles[i] = *tile
	}

	report := requireWangSeams(t, m, layer, set)
	assert.NotEmpty(t, report.Conflicts)

	gotWangTiles := make([]WangTile, len(set.WangTiles))
	for i, wangTile := range set.WangTiles {
		gotWangTiles[i] = *wangTile
	}
	gotTiles := make([]LayerTile, len(layer.Tiles))
	for i, tile := range layer.Tiles {
		gotTiles[i] = *tile
	}

	assert.Equal(t, wantWangTiles, gotWangTiles)
	assert.Equal(t, wantTiles, gotTiles)
}

// TestCheckWangSeamsDeterministic checks that repeated runs, on the same map
// and on a freshly loaded copy, produce exactly the same report.
func TestCheckWangSeamsDeterministic(t *testing.T) {
	path := filepath.Join(GetAssetsDirectory(), "wang_seams.tmx")

	m, err := LoadFile(path)
	require.NoError(t, err)
	require.Len(t, m.Layers, 1)
	require.Len(t, m.Tilesets, 1)
	require.Len(t, m.Tilesets[0].WangSets, 1)

	first := requireWangSeams(t, m, m.Layers[0], m.Tilesets[0].WangSets[0])
	second := requireWangSeams(t, m, m.Layers[0], m.Tilesets[0].WangSets[0])
	assert.True(t, reflect.DeepEqual(first, second), "report must be stable across runs on the same map")

	reloaded, err := LoadFile(path)
	require.NoError(t, err)
	third := requireWangSeams(t, reloaded, reloaded.Layers[0], reloaded.Tilesets[0].WangSets[0])
	assert.True(t, reflect.DeepEqual(first, third), "report must be stable across map reloads")
}

// TestCheckWangSeamsLoadedMap checks a TMX file end to end, including flip bits
// encoded in the layer's global tile IDs.
func TestCheckWangSeamsLoadedMap(t *testing.T) {
	m, err := LoadFile(filepath.Join(GetAssetsDirectory(), "wang_seams.tmx"))
	require.NoError(t, err)

	layer := m.Layers[0]
	set := m.Tilesets[0].WangSets[0]
	report := requireWangSeams(t, m, layer, set)

	assert.Equal(t, "Seams", report.WangSetName)
	assert.Equal(t, "SeamTiles", report.TilesetName)
	assert.Equal(t, layer.ID, report.LayerID)
	assert.Equal(t, layer.Name, report.LayerName)

	// The flipped tile in row 1 must be recognised as flipped.
	assert.True(t, layer.Tiles[m.Width].HorizontalFlip)
	assert.False(t, layer.Tiles[m.Width+1].HorizontalFlip)

	require.Len(t, report.Conflicts, 3)
	for _, conflict := range report.Conflicts {
		assert.Equal(t, WangSeamEdge, conflict.Kind)
		assert.Equal(t, WangSeamRight, conflict.Direction)
		assert.Equal(t, Right, conflict.A.Position)
		assert.Equal(t, Left, conflict.B.Position)
	}

	// Sorted by row and then column: (1,0), (2,0), (0,1).
	assert.Equal(t, []int{1, 2, 0}, []int{
		report.Conflicts[0].A.X,
		report.Conflicts[1].A.X,
		report.Conflicts[2].A.X,
	})
	assert.Equal(t, []int{0, 0, 1}, []int{
		report.Conflicts[0].A.Y,
		report.Conflicts[1].A.Y,
		report.Conflicts[2].A.Y,
	})

	first := report.Conflicts[0]
	assert.Equal(t, 1, first.A.ColorID)
	assert.Equal(t, 2, first.B.ColorID)
	assert.Equal(t, 3, report.Conflicts[1].A.ColorID, "the second row-0 conflict is water vs rock")
	assert.Equal(t, 1, report.Conflicts[1].B.ColorID)

	flipped := report.Conflicts[2]
	assert.Equal(t, 0, flipped.A.X)
	assert.Equal(t, 1, flipped.A.Y)
	assert.Equal(t, 2, flipped.A.ColorID, "the flipped tile's visible right edge is its original left edge")
	assert.True(t, flipped.A.Tile.HorizontalFlip)
	assert.Equal(t, uint32(4), flipped.A.Tile.TileID)
	assert.Equal(t, 1, flipped.B.ColorID)

	assert.Empty(t, report.Issues)
	assert.Equal(t, WangSeamStats{
		Cells:                 8,
		EmptyCells:            1,
		EdgeSeams:             10,
		EdgeSeamsChecked:      8,
		EdgeSeamsSkipped:      2,
		CornerVertices:        11,
		CornerVerticesSkipped: 11,
	}, report.Stats)
}
