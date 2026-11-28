package tiled

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

var (
	// ErrWangSeamNilArgument is returned when the seam check receives a nil map, layer or Wang set.
	ErrWangSeamNilArgument = errors.New("tiled: nil map, layer or wang set")
	// ErrWangSeamUnsupportedOrientation is returned when the map is not orthogonal.
	ErrWangSeamUnsupportedOrientation = errors.New("tiled: wang seam check requires an orthogonal map")
	// ErrWangSeamLayerSizeMismatch is returned when the layer does not contain
	// exactly map.Width * map.Height tiles.
	ErrWangSeamLayerSizeMismatch = errors.New("tiled: layer tile count does not match map dimensions")
	// ErrWangSeamSetNotInMap is returned when the Wang set does not belong to any
	// tileset referenced by the map.
	ErrWangSeamSetNotInMap = errors.New("tiled: wang set is not part of any map tileset")
)

// wangIDLength is the number of values in a post-Tiled-1.5 Wang ID: the four
// edges and four corners in the order top, top-right, right, bottom-right,
// bottom, bottom-left, left, top-left.
const wangIDLength = 8

// WangSeamKind tells whether a seam conflict was found on an edge or on a corner.
type WangSeamKind string

const (
	// WangSeamEdge is a conflict between the edge colors of two adjacent cells.
	WangSeamEdge WangSeamKind = "edge"
	// WangSeamCorner is a conflict between corner colors that share a vertex.
	WangSeamCorner WangSeamKind = "corner"
)

// WangSeamDirection is the direction from the A side of a conflict to the B side.
type WangSeamDirection string

const (
	// WangSeamRight means B is the cell immediately to the right of A.
	WangSeamRight WangSeamDirection = "right"
	// WangSeamDown means B is the cell immediately below A.
	WangSeamDown WangSeamDirection = "down"
	// WangSeamDownRight means B is the cell below and to the right of A.
	WangSeamDownRight WangSeamDirection = "down-right"
	// WangSeamDownLeft means B is the cell below and to the left of A.
	WangSeamDownLeft WangSeamDirection = "down-left"
)

// WangSeamIssueReason describes why a tile could not take part in the seam
// check. Cells with an issue never produce a conflict.
type WangSeamIssueReason string

const (
	// WangSeamNoTileset means the layer tile has no tileset attached.
	WangSeamNoTileset WangSeamIssueReason = "no-tileset"
	// WangSeamForeignTileset means the layer tile belongs to a tileset other
	// than the one that owns the checked Wang set.
	WangSeamForeignTileset WangSeamIssueReason = "foreign-tileset"
	// WangSeamUnknownTile means the layer tile has no wangtile entry in the set.
	WangSeamUnknownTile WangSeamIssueReason = "unknown-tile"
	// WangSeamBadWangID means the wangtile's WangID is malformed, has the wrong
	// number of values, or references a color outside the set.
	WangSeamBadWangID WangSeamIssueReason = "bad-wang-id"
)

// WangSeamTile describes the tile that produced one side of a conflict.
type WangSeamTile struct {
	// TileID is the local tile ID inside its tileset.
	TileID uint32
	// TilesetName is the name of the tile's tileset.
	TilesetName string
	// HorizontalFlip reports whether the tile is horizontally flipped on the layer.
	HorizontalFlip bool
	// VerticalFlip reports whether the tile is vertically flipped on the layer.
	VerticalFlip bool
	// DiagonalFlip reports whether the tile is diagonally flipped on the layer.
	DiagonalFlip bool
}

// WangSeamCell describes one side of a seam conflict: the cell position, which
// displayed edge or corner is involved, its Wang color and the source tile.
type WangSeamCell struct {
	// X and Y are the cell coordinates on the layer, with (0, 0) at the top left.
	X int
	Y int
	// Position is the displayed edge or corner that was compared.
	Position WangPosition
	// ColorID is the 1-based Wang color index. It is never zero in a conflict.
	ColorID int
	// Color is the Wang color referenced by ColorID. It is never nil in a conflict.
	Color *WangColor
	// Tile describes the tile drawn in this cell, including its flip flags.
	Tile WangSeamTile
}

// WangSeamConflict is one mismatching edge or corner between two cells.
type WangSeamConflict struct {
	// Kind is WangSeamEdge or WangSeamCorner.
	Kind WangSeamKind
	// Direction is the direction from A to B.
	Direction WangSeamDirection
	// A is the first side of the conflict.
	A WangSeamCell
	// B is the second side of the conflict.
	B WangSeamCell
}

// String returns a stable, human-readable description of the conflict.
func (c WangSeamConflict) String() string {
	return fmt.Sprintf("%s %s: (%d,%d) %s color %d vs (%d,%d) %s color %d",
		c.Kind, c.Direction,
		c.A.X, c.A.Y, c.A.Position, c.A.ColorID,
		c.B.X, c.B.Y, c.B.Position, c.B.ColorID)
}

// WangSeamIssue describes a non-empty cell that could not be evaluated.
type WangSeamIssue struct {
	// X and Y are the cell coordinates on the layer.
	X int
	Y int
	// TileID is the local tile ID of the cell's tile.
	TileID uint32
	// TilesetName is the name of the cell's tileset, if it has one.
	TilesetName string
	// Reason classifies the issue.
	Reason WangSeamIssueReason
	// Detail contains a human-readable explanation.
	Detail string
}

// String returns a stable, human-readable description of the issue.
func (i WangSeamIssue) String() string {
	return fmt.Sprintf("(%d,%d) tile %d: %s: %s", i.X, i.Y, i.TileID, i.Reason, i.Detail)
}

// WangSeamStats summarizes how much of the layer was actually checked.
type WangSeamStats struct {
	// Cells is the number of cells on the layer.
	Cells int
	// EmptyCells is the number of empty cells. Empty cells never conflict.
	EmptyCells int
	// UnusableCells is the number of non-empty cells reported in Issues.
	UnusableCells int
	// EdgeSeams is the number of adjacent cell pairs on the layer.
	EdgeSeams int
	// EdgeSeamsChecked is the number of pairs where both edge colors were defined.
	EdgeSeamsChecked int
	// EdgeSeamsSkipped is the number of pairs skipped because a cell was empty,
	// unusable, or had an undefined edge color.
	EdgeSeamsSkipped int
	// CornerVertices is the number of lattice vertices shared by at least two cells.
	CornerVertices int
	// CornerVerticesChecked is the number of vertices with at least two defined
	// corner colors.
	CornerVerticesChecked int
	// CornerVerticesSkipped is the number of shared vertices that could not be
	// compared because too few incident cells had a defined corner color.
	CornerVerticesSkipped int
}

// WangSeamReport is the deterministic result of checking one tile layer against
// one Wang set. Conflicts and Issues are sorted by cell coordinates.
type WangSeamReport struct {
	// LayerID and LayerName identify the checked layer.
	LayerID   uint32
	LayerName string
	// TilesetName is the name of the tileset that owns the Wang set.
	TilesetName string
	// WangSetName is the name of the checked Wang set.
	WangSetName string
	// Conflicts lists all mismatching edges and corners.
	Conflicts []WangSeamConflict
	// Issues lists all non-empty cells that could not be evaluated.
	Issues []WangSeamIssue
	// Stats summarizes the coverage of the check.
	Stats WangSeamStats
}

// HasConflicts reports whether the check found at least one seam mismatch.
func (r *WangSeamReport) HasConflicts() bool {
	return r != nil && len(r.Conflicts) > 0
}

// wangPositionCoords maps each Wang position to coordinates on a tile's 3x3
// lattice. Positions are laid out like the numbers on a numeric keypad, with
// edges in the middle and corners at the extremes.
var wangPositionCoords = [wangIDLength][2]int{
	{1, 0}, // Top
	{2, 0}, // TopRight
	{2, 1}, // Right
	{2, 2}, // BottomRight
	{1, 2}, // Bottom
	{0, 2}, // BottomLeft
	{0, 1}, // Left
	{0, 0}, // TopLeft
}

var wangPositionNames = [wangIDLength]string{
	"top",
	"top-right",
	"right",
	"bottom-right",
	"bottom",
	"bottom-left",
	"left",
	"top-left",
}

// String returns the Tiled name of the Wang position.
func (p WangPosition) String() string {
	if int(p) < 0 || int(p) >= len(wangPositionNames) {
		return fmt.Sprintf("WangPosition(%d)", int(p))
	}
	return wangPositionNames[p]
}

func wangCoordToPosition(x, y int) WangPosition {
	for pos, coord := range wangPositionCoords {
		if coord[0] == x && coord[1] == y {
			return WangPosition(pos)
		}
	}
	return WangPosition(-1)
}

// wangOriginalPosition maps a position in the rendered tile back to the
// position in the tile's Wang ID.
//
// Tiled applies the diagonal flip first, then the horizontal flip, then the
// vertical flip. Reading the rendered tile therefore means undoing those
// transforms in reverse: vertical, horizontal, diagonal.
func wangOriginalPosition(tile *LayerTile, displayed WangPosition) WangPosition {
	if int(displayed) < 0 || int(displayed) >= len(wangPositionCoords) {
		return displayed
	}
	p := wangPositionCoords[displayed]
	if tile.VerticalFlip {
		p[1] = 2 - p[1]
	}
	if tile.HorizontalFlip {
		p[0] = 2 - p[0]
	}
	if tile.DiagonalFlip {
		p[0], p[1] = p[1], p[0]
	}
	return wangCoordToPosition(p[0], p[1])
}

// parseWangID parses a post-Tiled-1.5 Wang ID and validates it against the
// number of colors in the set. A value of 0 means "no color"; positive values
// are 1-based indexes into the set's colors.
func parseWangID(raw string, colorCount int) ([wangIDLength]int, error) {
	var id [wangIDLength]int

	values := strings.Split(raw, ",")
	if len(values) != wangIDLength {
		return id, fmt.Errorf("wang id %q has %d values, want %d", raw, len(values), wangIDLength)
	}

	for i, value := range values {
		v, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return id, fmt.Errorf("wang id %q value %d is not an integer", raw, i+1)
		}
		if v < 0 {
			return id, fmt.Errorf("wang id %q value %d is negative", raw, i+1)
		}
		if v > colorCount {
			return id, fmt.Errorf("wang id %q references color %d but the set has %d colors", raw, v, colorCount)
		}
		id[i] = v
	}

	return id, nil
}

type wangSeamTileEntry struct {
	id  [wangIDLength]int
	err error
}

type wangSeamCellState struct {
	usable bool
	id     [wangIDLength]int
	tile   *LayerTile
}

type wangSeamChecker struct {
	m      *Map
	set    *WangSet
	report *WangSeamReport
	states []wangSeamCellState
}

// CheckWangSeams checks the edges and shared corners of a tile layer against a
// Wang set, taking the horizontal, vertical and diagonal flip flags of every
// cell into account.
//
// Only orthogonal finite maps are supported. Empty cells, cells from another
// tileset, tiles without a wangtile entry, malformed Wang IDs and undefined
// colors never panic and never produce a conflict; they are reported through
// Issues and Stats instead. The layer and the Wang set are not modified.
//
// Conflicts and issues are sorted by cell coordinates, so the report is stable
// across runs on unchanged data.
func (m *Map) CheckWangSeams(layer *Layer, wangSet *WangSet) (*WangSeamReport, error) {
	if m == nil || layer == nil || wangSet == nil {
		return nil, ErrWangSeamNilArgument
	}
	if m.Orientation != "orthogonal" {
		return nil, ErrWangSeamUnsupportedOrientation
	}
	if m.Width <= 0 || m.Height <= 0 || len(layer.Tiles) != m.Width*m.Height {
		return nil, ErrWangSeamLayerSizeMismatch
	}

	owner := wangSetOwner(m, wangSet)
	if owner == nil {
		return nil, ErrWangSeamSetNotInMap
	}

	report := &WangSeamReport{
		LayerID:     layer.ID,
		LayerName:   layer.Name,
		TilesetName: owner.Name,
		WangSetName: wangSet.Name,
		Stats: WangSeamStats{
			Cells: len(layer.Tiles),
		},
	}

	checker := &wangSeamChecker{
		m:      m,
		set:    wangSet,
		report: report,
		states: make([]wangSeamCellState, len(layer.Tiles)),
	}
	checker.classifyCells(layer)
	checker.checkEdges()
	checker.checkCorners()

	report.sort()

	return report, nil
}

func wangSetOwner(m *Map, set *WangSet) *Tileset {
	for _, tileset := range m.Tilesets {
		if tilesetContainsWangSet(tileset, set) {
			return tileset
		}
	}
	return nil
}

// tilesetContainsWangSet reports whether the Wang set is defined by the tileset.
// The same Wang set may be shared by more than one tileset, so membership is
// checked instead of comparing against a single owner.
func tilesetContainsWangSet(tileset *Tileset, set *WangSet) bool {
	if tileset == nil || set == nil {
		return false
	}
	for _, candidate := range tileset.WangSets {
		if candidate == set {
			return true
		}
	}
	return false
}

func (c *wangSeamChecker) classifyCells(layer *Layer) {
	index := make(map[uint32]wangSeamTileEntry, len(c.set.WangTiles))
	for _, wangTile := range c.set.WangTiles {
		if wangTile == nil {
			continue
		}
		if _, exists := index[wangTile.TileID]; exists {
			continue
		}
		id, err := parseWangID(wangTile.WangID, len(c.set.WangColors))
		index[wangTile.TileID] = wangSeamTileEntry{id: id, err: err}
	}

	for i, tile := range layer.Tiles {
		x := i % c.m.Width
		y := i / c.m.Width

		if tile == nil || tile.IsNil() {
			c.report.Stats.EmptyCells++
			continue
		}

		state := wangSeamCellState{tile: tile}

		switch {
		case tile.Tileset == nil:
			c.addIssue(x, y, tile, WangSeamNoTileset, "tile has no tileset")
		case !tilesetContainsWangSet(tile.Tileset, c.set):
			c.addIssue(x, y, tile, WangSeamForeignTileset,
				fmt.Sprintf("tile belongs to tileset %q, which does not define wang set %q", tile.Tileset.Name, c.set.Name))
		default:
			entry, ok := index[tile.ID]
			switch {
			case !ok:
				c.addIssue(x, y, tile, WangSeamUnknownTile,
					fmt.Sprintf("tile has no wangtile in set %q", c.set.Name))
			case entry.err != nil:
				c.addIssue(x, y, tile, WangSeamBadWangID, entry.err.Error())
			default:
				state.usable = true
				state.id = entry.id
			}
		}

		c.states[i] = state
	}
}

func (c *wangSeamChecker) addIssue(x, y int, tile *LayerTile, reason WangSeamIssueReason, detail string) {
	issue := WangSeamIssue{
		X:      x,
		Y:      y,
		TileID: tile.ID,
		Reason: reason,
		Detail: detail,
	}
	if tile.Tileset != nil {
		issue.TilesetName = tile.Tileset.Name
	}
	c.report.Issues = append(c.report.Issues, issue)
	c.report.Stats.UnusableCells++
}

func (c *wangSeamChecker) state(x, y int) *wangSeamCellState {
	return &c.states[y*c.m.Width+x]
}

// colorAt returns the 1-based Wang color visible at a displayed position, or 0
// when the position is unset, the cell is unusable, or the color is missing.
func (c *wangSeamChecker) colorAt(state *wangSeamCellState, displayed WangPosition) int {
	if state == nil || !state.usable || state.tile == nil {
		return 0
	}
	original := wangOriginalPosition(state.tile, displayed)
	if int(original) < 0 || int(original) >= len(state.id) {
		return 0
	}
	id := state.id[original]
	if id <= 0 || id > len(c.set.WangColors) || c.set.WangColors[id-1] == nil {
		return 0
	}
	return id
}

func (c *wangSeamChecker) cell(x, y int, position WangPosition, colorID int, tile *LayerTile) WangSeamCell {
	return WangSeamCell{
		X:        x,
		Y:        y,
		Position: position,
		ColorID:  colorID,
		Color:    c.set.WangColors[colorID-1],
		Tile: WangSeamTile{
			TileID:         tile.ID,
			TilesetName:    tile.Tileset.Name,
			HorizontalFlip: tile.HorizontalFlip,
			VerticalFlip:   tile.VerticalFlip,
			DiagonalFlip:   tile.DiagonalFlip,
		},
	}
}

func (c *wangSeamChecker) checkEdges() {
	for y := 0; y < c.m.Height; y++ {
		for x := 0; x+1 < c.m.Width; x++ {
			c.checkEdge(x, y, Right, x+1, y, Left, WangSeamRight)
		}
	}
	for y := 0; y+1 < c.m.Height; y++ {
		for x := 0; x < c.m.Width; x++ {
			c.checkEdge(x, y, Bottom, x, y+1, Top, WangSeamDown)
		}
	}
}

func (c *wangSeamChecker) checkEdge(
	ax, ay int, aPosition WangPosition,
	bx, by int, bPosition WangPosition,
	direction WangSeamDirection,
) {
	stats := &c.report.Stats
	stats.EdgeSeams++

	a := c.state(ax, ay)
	b := c.state(bx, by)
	aColor := c.colorAt(a, aPosition)
	bColor := c.colorAt(b, bPosition)
	if !a.usable || !b.usable || aColor == 0 || bColor == 0 {
		stats.EdgeSeamsSkipped++
		return
	}
	stats.EdgeSeamsChecked++

	if aColor == bColor {
		return
	}

	c.report.Conflicts = append(c.report.Conflicts, WangSeamConflict{
		Kind:      WangSeamEdge,
		Direction: direction,
		A:         c.cell(ax, ay, aPosition, aColor, a.tile),
		B:         c.cell(bx, by, bPosition, bColor, b.tile),
	})
}

type wangSeamCornerCell struct {
	x, y     int
	position WangPosition
}

func (c *wangSeamChecker) checkCorners() {
	// Every lattice vertex can be shared by up to four cells. Iterating over
	// all vertices (including the map border) also covers vertices where only
	// two cells meet, for example along the top edge of the map.
	for vy := 0; vy <= c.m.Height; vy++ {
		for vx := 0; vx <= c.m.Width; vx++ {
			c.checkCornerVertex(vx, vy)
		}
	}
}

type wangSeamCornerEntry struct {
	index int
	cell  wangSeamCornerCell
	color int
	tile  *LayerTile
}

func (c *wangSeamChecker) checkCornerVertex(vx, vy int) {
	cells := [4]wangSeamCornerCell{
		{vx - 1, vy - 1, BottomRight}, // north-west cell
		{vx, vy - 1, BottomLeft},      // north-east cell
		{vx - 1, vy, TopRight},        // south-west cell
		{vx, vy, TopLeft},             // south-east cell
	}

	present := 0
	for _, cell := range cells {
		if cell.x >= 0 && cell.x < c.m.Width && cell.y >= 0 && cell.y < c.m.Height {
			present++
		}
	}
	if present < 2 {
		// A map corner only touches one cell, so there is nothing to compare.
		return
	}

	stats := &c.report.Stats
	stats.CornerVertices++

	defined := make([]wangSeamCornerEntry, 0, 4)
	for i, cell := range cells {
		if cell.x < 0 || cell.x >= c.m.Width || cell.y < 0 || cell.y >= c.m.Height {
			continue
		}
		state := c.state(cell.x, cell.y)
		color := c.colorAt(state, cell.position)
		if color == 0 {
			continue
		}
		defined = append(defined, wangSeamCornerEntry{
			index: i,
			cell:  cell,
			color: color,
			tile:  state.tile,
		})
	}

	if len(defined) < 2 {
		stats.CornerVerticesSkipped++
		return
	}
	stats.CornerVerticesChecked++

	// Corners that share a vertex should all carry the same color. Use the
	// first defined corner in a fixed cell order as the reference and report
	// the first corner that differs, so each vertex yields at most one conflict.
	reference := defined[0]
	for _, other := range defined[1:] {
		if other.color == reference.color {
			continue
		}
		c.report.Conflicts = append(c.report.Conflicts, WangSeamConflict{
			Kind:      WangSeamCorner,
			Direction: wangCornerDirection(reference.index, other.index),
			A:         c.cell(reference.cell.x, reference.cell.y, reference.cell.position, reference.color, reference.tile),
			B:         c.cell(other.cell.x, other.cell.y, other.cell.position, other.color, other.tile),
		})
		break
	}
}

func wangCornerDirection(a, b int) WangSeamDirection {
	switch {
	case a == 0 && b == 1, a == 2 && b == 3:
		return WangSeamRight
	case a == 0 && b == 2, a == 1 && b == 3:
		return WangSeamDown
	case a == 0 && b == 3:
		return WangSeamDownRight
	case a == 1 && b == 2:
		return WangSeamDownLeft
	default:
		return WangSeamRight
	}
}

func (r *WangSeamReport) sort() {
	sort.SliceStable(r.Conflicts, func(i, j int) bool {
		return wangSeamConflictLess(r.Conflicts[i], r.Conflicts[j])
	})
	sort.SliceStable(r.Issues, func(i, j int) bool {
		a, b := r.Issues[i], r.Issues[j]
		if a.Y != b.Y {
			return a.Y < b.Y
		}
		if a.X != b.X {
			return a.X < b.X
		}
		if a.Reason != b.Reason {
			return a.Reason < b.Reason
		}
		return a.TileID < b.TileID
	})
}

func wangSeamConflictLess(a, b WangSeamConflict) bool {
	if a.A.Y != b.A.Y {
		return a.A.Y < b.A.Y
	}
	if a.A.X != b.A.X {
		return a.A.X < b.A.X
	}
	if a.Kind != b.Kind {
		return a.Kind == WangSeamEdge
	}
	if a.B.Y != b.B.Y {
		return a.B.Y < b.B.Y
	}
	if a.B.X != b.B.X {
		return a.B.X < b.B.X
	}
	if a.A.Position != b.A.Position {
		return a.A.Position < b.A.Position
	}
	if a.B.Position != b.B.Position {
		return a.B.Position < b.B.Position
	}
	if a.A.ColorID != b.A.ColorID {
		return a.A.ColorID < b.A.ColorID
	}
	return a.B.ColorID < b.B.ColorID
}
