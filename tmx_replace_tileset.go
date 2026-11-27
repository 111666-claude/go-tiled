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

package tiled

import (
	"errors"
	"fmt"
	"sort"
)

// Errors returned when replacing a tileset and remapping its GIDs.
var (
	// ErrNilTileset is returned when the old or new tileset argument is nil.
	ErrNilTileset = errors.New("tiled: tileset must not be nil")
	// ErrTilesetNotInMap is returned when the tileset to replace is not referenced by the map.
	ErrTilesetNotInMap = errors.New("tiled: tileset is not referenced by the map")
	// ErrNilTileMapping is returned when the local tile ID mapping is nil.
	ErrNilTileMapping = errors.New("tiled: tile ID mapping must not be nil")
	// ErrTileIDMappingMissing is returned when a tile references a local ID that has no mapping.
	ErrTileIDMappingMissing = errors.New("tiled: missing tile ID mapping")
	// ErrDuplicateTileMapping is returned when two source local IDs map to the same target local ID.
	ErrDuplicateTileMapping = errors.New("tiled: duplicate target tile ID in mapping")
	// ErrTileIDOutOfRange is returned when a source or target local ID is outside the tileset range.
	ErrTileIDOutOfRange = errors.New("tiled: tile ID is out of tileset range")
	// ErrGIDRangeConflict is returned when the new tileset GID range overlaps a GID range of another tileset.
	ErrGIDRangeConflict = errors.New("tiled: new tileset GID range conflicts with another tileset")
)

// ReplaceTileset returns an independent copy of the map in which oldTileset
// is replaced by newTileset and every tile reference pointing at the old
// tileset is remapped using the local tile ID mapping.
//
// The mapping keys are local tile IDs inside oldTileset and the values are the
// corresponding local tile IDs inside newTileset. The new tileset is installed
// with its own FirstGID and all affected global tile IDs are rebuilt relative
// to it. Horizontal, vertical and diagonal flip flags are preserved.
//
// Only tile layers and tile objects that reference oldTileset are changed;
// other tilesets, layer order, properties and object coordinates are kept as
// they are. The original map and all of its data are left untouched.
//
// The call fails (returning a nil map and an error) when a referenced local ID
// has no mapping, a target local ID is duplicated or out of range, or the new
// tileset GID range conflicts with another tileset of the map.
func (m *Map) ReplaceTileset(oldTileset, newTileset *Tileset, tileMapping map[uint32]uint32) (*Map, error) {
	if oldTileset == nil || newTileset == nil {
		return nil, ErrNilTileset
	}
	if tileMapping == nil {
		return nil, ErrNilTileMapping
	}

	oldIndex := -1
	for i, ts := range m.Tilesets {
		if ts == oldTileset {
			oldIndex = i
			break
		}
	}
	if oldIndex < 0 {
		return nil, ErrTilesetNotInMap
	}

	oldTileCount := tilesetTileCount(oldTileset)
	newTileCount := tilesetTileCount(newTileset)
	if oldTileCount == 0 || newTileCount == 0 {
		return nil, ErrTileIDOutOfRange
	}

	// Validate every mapping entry: source must be inside the old tileset,
	// target must be inside the new tileset and must not be duplicated.
	targetSeen := make(map[uint32]struct{}, len(tileMapping))
	for sourceID, targetID := range tileMapping {
		if sourceID >= oldTileCount {
			return nil, fmt.Errorf("%w: source local ID %d is not within tileset range [0, %d)",
				ErrTileIDOutOfRange, sourceID, oldTileCount)
		}
		if targetID >= newTileCount {
			return nil, fmt.Errorf("%w: target local ID %d is not within tileset range [0, %d)",
				ErrTileIDOutOfRange, targetID, newTileCount)
		}
		if _, exists := targetSeen[targetID]; exists {
			return nil, fmt.Errorf("%w: local ID %d", ErrDuplicateTileMapping, targetID)
		}
		targetSeen[targetID] = struct{}{}
	}

	// Build an independent copy of the new tileset (installed with its own
	// FirstGID) and make sure its global GID range does not collide with the
	// ranges of the remaining tilesets.
	replacement := copyTileset(newTileset)
	replacement.FirstGID = newTileset.FirstGID

	newStart, newEnd := tilesetGIDRange(replacement)
	for i, ts := range m.Tilesets {
		if i == oldIndex {
			continue
		}
		start, end := tilesetGIDRange(ts)
		if gIDRangesOverlap(newStart, newEnd, start, end) {
			return nil, fmt.Errorf("%w: tileset %q range [%d, %d) overlaps range [%d, %d)",
				ErrGIDRangeConflict, ts.Name, newStart, newEnd, start, end)
		}
	}

	// All validation happens before any data is copied, so the original map
	// is guaranteed to be unchanged on failure.
	newMap := m.deepCopy()

	// Layer tiles inside the copy reference the copied old tileset, not the
	// pointer passed by the caller, so the copy has to be resolved first.
	oldCopy := newMap.Tilesets[oldIndex]
	newMap.Tilesets[oldIndex] = replacement

	// TileGIDToTile resolves GIDs by walking the tileset slice backwards,
	// which requires the tilesets to stay ordered by FirstGID. Re-sort the
	// copy so the replacement's new firstgid cannot break GID resolution;
	// LayerTile entries hold tileset pointers, so they are unaffected.
	sort.SliceStable(newMap.Tilesets, func(i, j int) bool {
		return newMap.Tilesets[i].FirstGID < newMap.Tilesets[j].FirstGID
	})

	// Remap tile layers and tile objects recursively, including group layers.
	for _, layer := range newMap.Layers {
		if err := remapLayerTiles(layer, oldCopy, replacement, tileMapping); err != nil {
			return nil, err
		}
	}
	for _, group := range newMap.Groups {
		if err := remapGroupTiles(group, oldCopy, replacement, tileMapping); err != nil {
			return nil, err
		}
	}
	for _, objectGroup := range newMap.ObjectGroups {
		if err := remapObjectGroup(objectGroup, oldCopy, replacement, tileMapping); err != nil {
			return nil, err
		}
	}

	return newMap, nil
}

// tilesetTileCount returns how many local tiles the tileset defines. A
// tileset without an explicit tile count falls back to the number of explicit
// tile entries, which is always valid for image collection tilesets.
func tilesetTileCount(ts *Tileset) uint32 {
	if ts.TileCount > 0 {
		return uint32(ts.TileCount)
	}
	return uint32(len(ts.Tiles))
}

// tilesetGIDRange returns the half-open global GID interval [start, end)
// covered by the tileset. A zero tile count produces an empty interval.
func tilesetGIDRange(ts *Tileset) (start, end uint32) {
	start = ts.FirstGID
	count := tilesetTileCount(ts)
	if count == 0 {
		return start, start
	}
	return start, start + count
}

// gIDRangesOverlap reports whether two half-open GID intervals intersect.
func gIDRangesOverlap(startA, endA, startB, endB uint32) bool {
	return startA < endB && startB < endA
}

// remapLayerTiles rewrites the tiles of a single tile layer. Only tiles
// referencing the old tileset are touched; the flip flags are preserved.
func remapLayerTiles(layer *Layer, oldTileset, newTileset *Tileset, tileMapping map[uint32]uint32) error {
	for _, tile := range layer.Tiles {
		if tile == nil || tile.Nil || tile.Tileset != oldTileset {
			continue
		}
		targetID, ok := tileMapping[tile.ID]
		if !ok {
			return fmt.Errorf("%w: local ID %d", ErrTileIDMappingMissing, tile.ID)
		}
		tile.ID = targetID
		tile.Tileset = newTileset
	}
	return nil
}

// remapGroupTiles walks the full group layer hierarchy and remaps every tile
// layer and tile object group found inside it.
func remapGroupTiles(group *Group, oldTileset, newTileset *Tileset, tileMapping map[uint32]uint32) error {
	for _, layer := range group.Layers {
		if err := remapLayerTiles(layer, oldTileset, newTileset, tileMapping); err != nil {
			return err
		}
	}
	for _, objectGroup := range group.ObjectGroups {
		if err := remapObjectGroup(objectGroup, oldTileset, newTileset, tileMapping); err != nil {
			return err
		}
	}
	for _, child := range group.Groups {
		if err := remapGroupTiles(child, oldTileset, newTileset, tileMapping); err != nil {
			return err
		}
	}
	return nil
}

// remapObjectGroup rewrites the GIDs of tile objects in an object layer. The
// bare global ID is resolved against the old tileset, remapped locally and
// rebuilt against the new first GID while the flip flag bits are retained.
func remapObjectGroup(group *ObjectGroup, oldTileset, newTileset *Tileset, tileMapping map[uint32]uint32) error {
	oldStart, oldEnd := tilesetGIDRange(oldTileset)
	for _, object := range group.Objects {
		if object.GID == 0 {
			continue
		}
		bareGID := object.GID &^ tileFlip
		if bareGID < oldStart || bareGID >= oldEnd {
			continue
		}
		localID := bareGID - oldTileset.FirstGID
		targetID, ok := tileMapping[localID]
		if !ok {
			return fmt.Errorf("%w: local ID %d", ErrTileIDMappingMissing, localID)
		}
		object.GID = (object.GID & tileFlip) | (newTileset.FirstGID + targetID)
	}
	return nil
}
