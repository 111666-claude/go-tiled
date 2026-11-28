/*
Copyright (c) 2021 Lauris Bukšis-Haberkorns <lauris@nix.lv>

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
	"fmt"
)

// DiagnosticKind identifies the kind of semantic problem reported by a
// [Diagnostic].
type DiagnosticKind string

const (
	// DiagnosticUnknownTileset is reported when a tile GID does not fall into
	// the GID range of any tileset referenced by the map. GID 0 (the empty
	// tile) is never reported.
	DiagnosticUnknownTileset DiagnosticKind = "unknown_tileset"
	// DiagnosticTileOutOfRange is reported when a tile GID resolves to a
	// tileset but its local tile ID is outside of the tileset.
	DiagnosticTileOutOfRange DiagnosticKind = "tile_out_of_range"
	// DiagnosticAnimationFrameOutOfRange is reported when an animation frame
	// references a local tile ID that is outside of its parent tileset.
	DiagnosticAnimationFrameOutOfRange DiagnosticKind = "animation_frame_out_of_range"
	// DiagnosticTemplateUnresolved is reported when an object references an
	// external template that could not be loaded or decoded.
	DiagnosticTemplateUnresolved DiagnosticKind = "template_unresolved"
)

// Diagnostic describes a single independently discoverable semantic problem
// in a loaded [Map]. Diagnostics never describe syntax or decoding errors:
// those are returned by the load functions instead.
//
// Only the fields that are relevant for [Diagnostic.Kind] are populated.
type Diagnostic struct {
	// Kind is the error type of this diagnostic.
	Kind DiagnosticKind
	// Message is a human readable description of the problem.
	Message string

	// LayerName is the name of the tile layer or object layer the problem was
	// found in. It is empty for problems that are not located on a layer, such
	// as invalid animation frames inside a tileset.
	LayerName string
	// LayerID is the unique ID of the layer the problem was found in, or 0 when
	// the problem is not located on a layer.
	LayerID uint32
	// ObjectName is the name of the object the problem was found on. It is
	// empty when the problem is not located on a map object.
	ObjectName string
	// ObjectID is the unique ID of the object the problem was found on, or 0
	// when the problem is not located on a map object.
	ObjectID uint32
	// TilesetName is the name of the tileset involved in the problem. It is
	// empty for [DiagnosticTemplateUnresolved].
	TilesetName string
	// TilesetIndex is the zero based index of the tileset in [Map.Tilesets], or
	// -1 when the tileset is not part of the map tilesets (for example a
	// tileset embedded in a template) or when no tileset is involved.
	TilesetIndex int

	// GID is the raw global tile ID as stored in the map, including any Tiled
	// flip bits. It is 0 for problems that do not reference a GID.
	GID uint32
	// BareGID is the global tile ID with the flip bits removed. It is 0 for
	// problems that do not reference a GID.
	BareGID uint32
	// TileID is the local tile ID within [Diagnostic.TilesetName]. It is 0 for
	// problems without a local tile ID, note that 0 is also a valid tile ID.
	TileID uint32
	// X is the column of the problematic tile inside its tile layer, or -1 when
	// the problem is not located at a tile layer cell.
	X int
	// Y is the row of the problematic tile inside its tile layer, or -1 when
	// the problem is not located at a tile layer cell.
	Y int
	// Frame is the zero based index of the problematic animation frame inside
	// its animation, or -1 when the problem is not an animation frame.
	Frame int
	// TemplateSource is the unresolved template reference, and only populated
	// for [DiagnosticTemplateUnresolved].
	TemplateSource string
}

// Error implements the error interface.
func (d *Diagnostic) Error() string {
	return d.Message
}

// Diagnostics is a collection of semantic map problems. It is always returned
// in a stable order following the Tiled document walk: tileset problems first
// (in [Map.Tilesets] order), then tile layers, object layers and groups in
// the order in which Tiled stores them, cells and objects within each layer
// being reported in their own order.
type Diagnostics []*Diagnostic

// Error implements the error interface and returns nil when there are no
// diagnostics.
func (d Diagnostics) Error() string {
	if len(d) == 0 {
		return ""
	}
	return fmt.Sprintf("tiled: map validation found %d problem(s)", len(d))
}

// AsError returns the diagnostics as an error, or nil when there are no
// diagnostics.
func (d Diagnostics) AsError() error {
	if len(d) == 0 {
		return nil
	}
	return d
}

// Validate performs read-only semantic validation of the already loaded map
// and returns every independently discoverable problem. The map itself is
// never modified and no external resources are loaded, therefore calling
// Validate does not change the result of any later load or lookup call.
//
// The empty GID 0, legal Tiled flip bits and sparse tile IDs (local IDs that
// have no explicit <tile> element but are inside the tileset) are treated as
// valid, matching Tiled semantics. Tilesets or templates that are not
// referenced by the map are not reported.
func (m *Map) Validate() Diagnostics {
	if m == nil {
		return nil
	}
	v := &validator{
		m:            m,
		tilesetIndex: make(map[*Tileset]int, len(m.Tilesets)),
		scannedTiles: map[*Tileset]bool{},
	}
	for i, ts := range m.Tilesets {
		v.tilesetIndex[ts] = i
	}

	// Tileset-wide problems (invalid animation frames) are reported first so
	// that every tile referencing the broken tileset gets a stable context.
	for _, ts := range m.Tilesets {
		v.checkTileset(ts)
	}

	for _, l := range m.Layers {
		v.checkLayer(l)
	}
	for _, g := range m.ObjectGroups {
		v.checkObjectGroup(g)
	}
	for _, g := range m.Groups {
		v.checkGroup(g)
	}

	return v.diags
}

type validator struct {
	m            *Map
	diags        Diagnostics
	tilesetIndex map[*Tileset]int
	scannedTiles map[*Tileset]bool
}

// add records a diagnostic. Diagnostics are kept in walk order, which is the
// documented stable presentation order.
func (v *validator) add(d *Diagnostic) {
	v.diags = append(v.diags, d)
}

// checkGroup walks a group layer recursively in Tiled document order: nested
// groups, then tile layers, object layers and image layers.
func (v *validator) checkGroup(g *Group) {
	if g == nil {
		return
	}
	for _, sub := range g.Groups {
		v.checkGroup(sub)
	}
	for _, l := range g.Layers {
		v.checkLayer(l)
	}
	for _, og := range g.ObjectGroups {
		v.checkObjectGroup(og)
	}
}

// checkLayer validates every non-empty tile cell of a tile layer.
func (v *validator) checkLayer(l *Layer) {
	if l == nil {
		return
	}
	width := v.m.Width
	for i, t := range l.Tiles {
		if t == nil || t.Nil {
			continue
		}
		x, y := -1, -1
		if width > 0 {
			x = i % width
			y = i / width
		}
		// Reconstruct the raw GID including flip bits from the decoded tile.
		// A tile without a tileset can only exist on a manually built map and
		// can never resolve, so report it as an unknown tileset reference.
		if t.Tileset == nil {
			d := &Diagnostic{
				Kind:    DiagnosticUnknownTileset,
				Message: fmt.Sprintf("tiled: tile at (%d,%d) has no tileset", x, y),
				GID:     t.ID,
				BareGID: t.ID,
				TileID:  t.ID,
				Frame:   -1,
			}
			layerLocation{layer: l, x: x, y: y}.apply(d)
			v.add(d)
			continue
		}
		gid := t.Tileset.FirstGID + t.ID
		if t.HorizontalFlip {
			gid |= tileHorizontalFlipMask
		}
		if t.VerticalFlip {
			gid |= tileVerticalFlipMask
		}
		if t.DiagonalFlip {
			gid |= tileDiagonalFlipMask
		}
		v.checkGID(gid, layerLocation{layer: l, x: x, y: y})
	}
}

// checkObjectGroup validates the tile GID and template reference of every
// object in an object layer.
func (v *validator) checkObjectGroup(g *ObjectGroup) {
	if g == nil {
		return
	}
	for _, o := range g.Objects {
		if o == nil {
			continue
		}
		if o.GID != 0 {
			v.checkGID(o.GID, objectLocation{group: g, object: o})
		}
		if len(o.TemplateSource) > 0 && (!o.TemplateLoaded || o.Template == nil) {
			v.add(&Diagnostic{
				Kind:           DiagnosticTemplateUnresolved,
				Message:        fmt.Sprintf("tiled: object %q (id=%d) references template %q that could not be resolved", objectDisplayName(o), o.ID, o.TemplateSource),
				LayerName:      g.Name,
				LayerID:        g.ID,
				ObjectName:     o.Name,
				ObjectID:       o.ID,
				TilesetIndex:   -1,
				X:              -1,
				Y:              -1,
				Frame:          -1,
				TemplateSource: o.TemplateSource,
			})
			continue
		}
		// The tileset embedded in a loaded template is not part of Map.Tilesets
		// but its animation frames must still be valid.
		if o.Template != nil && o.Template.Tileset != nil {
			v.checkTileset(o.Template.Tileset)
		}
	}
}

// checkTileset validates the animation frames of every explicitly defined
// tile. Tilesets are scanned only once even when several objects reference
// the same template tileset.
func (v *validator) checkTileset(ts *Tileset) {
	if ts == nil || v.scannedTiles[ts] {
		return
	}
	v.scannedTiles[ts] = true

	for _, tile := range ts.Tiles {
		if tile == nil {
			continue
		}
		for frameIndex, frame := range tile.Animation {
			if frame == nil {
				continue
			}
			if count, ok := tilesetTileCount(ts); ok && int(frame.TileID) >= count {
				index, inMap := v.tilesetIndex[ts]
				if !inMap {
					index = -1
				}
				v.add(&Diagnostic{
					Kind:         DiagnosticAnimationFrameOutOfRange,
					Message:      fmt.Sprintf("tiled: animation frame %d of tile %d in tileset %q references local tile ID %d but the tileset only contains %d tile(s)", frameIndex, tile.ID, tilesetDisplayName(ts), frame.TileID, count),
					TilesetName:  ts.Name,
					TilesetIndex: index,
					TileID:       frame.TileID,
					X:            -1,
					Y:            -1,
					Frame:        frameIndex,
				})
			}
		}
	}
}

type gidLocation interface {
	apply(d *Diagnostic)
}

type layerLocation struct {
	layer *Layer
	x, y  int
}

func (l layerLocation) apply(d *Diagnostic) {
	d.LayerName = l.layer.Name
	d.LayerID = l.layer.ID
	d.X = l.x
	d.Y = l.y
	d.ObjectID = 0
	d.TilesetIndex = -1
}

type objectLocation struct {
	group  *ObjectGroup
	object *Object
}

func (l objectLocation) apply(d *Diagnostic) {
	d.LayerName = l.group.Name
	d.LayerID = l.group.ID
	d.ObjectName = l.object.Name
	d.ObjectID = l.object.ID
	d.X = -1
	d.Y = -1
	d.TilesetIndex = -1
}

// checkGID resolves a raw GID against the map tilesets and reports an unknown
// tileset or an out of range local tile ID. GID 0 is the empty tile and is
// always valid.
func (v *validator) checkGID(gid uint32, location gidLocation) {
	bare := gid &^ tileFlip
	if bare == 0 {
		return
	}

	ts, localID, ok := v.resolveTileset(bare)
	if !ok {
		d := &Diagnostic{
			Kind:    DiagnosticUnknownTileset,
			Message: fmt.Sprintf("tiled: GID %d does not match any tileset", bare),
			GID:     gid,
			BareGID: bare,
			TileID:  bare,
			Frame:   -1,
		}
		location.apply(d)
		v.add(d)
		return
	}

	d := &Diagnostic{
		GID:     gid,
		BareGID: bare,
		TileID:  localID,
		Frame:   -1,
	}
	location.apply(d)
	d.TilesetName = ts.Name
	if idx, found := v.tilesetIndex[ts]; found {
		d.TilesetIndex = idx
	}

	if count, exists := tilesetTileCount(ts); exists && int(localID) >= count {
		d.Kind = DiagnosticTileOutOfRange
		d.Message = fmt.Sprintf("tiled: GID %d maps to local tile ID %d of tileset %q but the tileset only contains %d tile(s)", bare, localID, tilesetDisplayName(ts), count)
		v.add(d)
	}
}

// resolveTileset returns the tileset that owns the given bare (flip bits
// removed) GID together with the local tile ID, mirroring
// [Map.TileGIDToTile] without loading any external resource.
func (v *validator) resolveTileset(bare uint32) (*Tileset, uint32, bool) {
	for i := len(v.m.Tilesets) - 1; i >= 0; i-- {
		ts := v.m.Tilesets[i]
		if ts != nil && ts.FirstGID <= bare {
			return ts, bare - ts.FirstGID, true
		}
	}
	return nil, 0, false
}

// tilesetTileCount returns the number of tiles in a tileset. The ok result is
// false when the count cannot be determined from the loaded data, in which
// case local tile ID bounds must not be enforced.
func tilesetTileCount(ts *Tileset) (count int, ok bool) {
	if ts.TileCount > 0 {
		return ts.TileCount, true
	}
	// Image collection tilesets always carry an explicit tilecount. For image
	// based tilesets without one, derive the count from the image geometry,
	// matching how Tiled computes the number of tile cells.
	if ts.Image != nil && ts.Columns > 0 && ts.TileWidth > 0 && ts.TileHeight > 0 {
		columns := ts.Columns
		rows := (ts.Image.Height - ts.Margin + ts.Spacing) / (ts.TileHeight + ts.Spacing)
		if rows > 0 {
			return columns * rows, true
		}
	}
	return 0, false
}

func tilesetDisplayName(ts *Tileset) string {
	if ts.Name != "" {
		return ts.Name
	}
	if ts.Source != "" {
		return ts.Source
	}
	return "unnamed"
}

func objectDisplayName(o *Object) string {
	if o.Name != "" {
		return o.Name
	}
	return fmt.Sprintf("object-%d", o.ID)
}
