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
	"bytes"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// replaceTilesetTestMap is a fixed two-tileset map used to verify GID
// remapping. Tileset A (firstgid 1, 10 local tiles) is replaced by tileset
// A2 (firstgid 20, 10 local tiles), while tileset B (firstgid 11) must stay
// untouched. The single tile layer contains:
//
//	row 0: local A1 (GID 2), empty, local B0 (GID 11), local A0 (GID 1)
//	row 1: local A1 horizontally+vertically flipped, local A2, empty, local B2
//
// and the object layer contains a tile object using local A5 (GID 6).
const replaceTilesetTestMap = `<?xml version="1.0" encoding="UTF-8"?>
<map version="1.2" tiledversion="1.2.3" orientation="orthogonal" renderorder="right-down" width="4" height="2" tilewidth="16" tileheight="16" infinite="0" nextlayerid="4" nextobjectid="3">
 <properties>
  <property name="mapProp" value="keep"/>
 </properties>
 <tileset firstgid="1" name="tileset-a" tilewidth="16" tileheight="16" tilecount="10" columns="5">
  <image source="a.png" width="80" height="32"/>
 </tileset>
 <tileset firstgid="11" name="tileset-b" tilewidth="16" tileheight="16" tilecount="4" columns="2">
  <image source="b.png" width="32" height="32"/>
 </tileset>
 <layer id="1" name="ground" width="4" height="2">
  <data encoding="csv">
2,0,11,1,
3221225474,3,0,13
</data>
 </layer>
 <objectgroup id="2" name="objects">
  <object id="1" name="spawn" gid="6" x="10.5" y="20.25" width="16" height="16"/>
 </objectgroup>
</map>`

// replaceTilesetGroupMap nests the same kind of layer inside a group layer so
// the recursive remapping can be verified.
const replaceTilesetGroupMap = `<?xml version="1.0" encoding="UTF-8"?>
<map version="1.2" tiledversion="1.2.3" orientation="orthogonal" renderorder="right-down" width="2" height="1" tilewidth="16" tileheight="16" infinite="0" nextlayerid="3" nextobjectid="1">
 <tileset firstgid="1" name="tileset-a" tilewidth="16" tileheight="16" tilecount="5" columns="5">
  <image source="a.png" width="80" height="16"/>
 </tileset>
 <group id="2" name="group">
  <layer id="1" name="nested" width="2" height="1">
   <data encoding="csv">
1,2
</data>
  </layer>
 </group>
</map>`

func loadReplaceTestMap(t *testing.T, content string) *Map {
	t.Helper()
	m, err := LoadReader(GetAssetsDirectory(), bytes.NewBufferString(content))
	require.NoError(t, err)
	require.NotNil(t, m)
	return m
}

func newReplacementTileset() *Tileset {
	return &Tileset{
		Name:         "tileset-a2",
		FirstGID:     20,
		TileWidth:    16,
		TileHeight:   16,
		TileCount:    10,
		Columns:      5,
		SourceLoaded: true,
		Image:        &Image{Source: "a2.png", Width: 80, Height: 32},
	}
}

func replaceTestMapping() map[uint32]uint32 {
	return map[uint32]uint32{
		0: 2,
		1: 3,
		2: 4,
		5: 7,
	}
}

// findTileset returns the tileset with the given firstgid. The tileset slice
// of a replaced map is kept sorted by FirstGID, so tilesets must be located by
// their firstgid rather than by a fixed index.
func findTileset(t *testing.T, m *Map, firstGID uint32) *Tileset {
	t.Helper()
	for _, ts := range m.Tilesets {
		if ts.FirstGID == firstGID {
			return ts
		}
	}
	t.Fatalf("tileset with firstgid %d not found", firstGID)
	return nil
}

func TestReplaceTilesetRemapsFixedTwoTilesetMap(t *testing.T) {
	m := loadReplaceTestMap(t, replaceTilesetTestMap)
	oldTileset := m.Tilesets[0]
	otherTileset := m.Tilesets[1]

	newTileset := newReplacementTileset()
	newMap, err := m.ReplaceTileset(oldTileset, newTileset, replaceTestMapping())
	require.NoError(t, err)
	require.NotNil(t, newMap)
	require.NotSame(t, m, newMap)

	// Tileset list stays sorted by FirstGID: tileset B (11) first, then the
	// replacement (20). Both are independent copies.
	require.Len(t, newMap.Tilesets, 2)
	replacement := findTileset(t, newMap, 20)
	preserved := findTileset(t, newMap, 11)
	assert.Equal(t, "tileset-a2", replacement.Name)
	assert.Equal(t, "a2.png", replacement.Image.Source)
	assert.NotSame(t, otherTileset, preserved)
	assert.Equal(t, otherTileset.Name, preserved.Name)
	assert.Equal(t, otherTileset.FirstGID, preserved.FirstGID)

	layer := newMap.Layers[0]
	require.Len(t, layer.Tiles, 8)

	// First row: GID 2 was old firstgid 1 + local 1. Local 1 maps to local 3
	// of the new tileset (firstgid 20), so the new bare GID must be 23.
	tile := layer.Tiles[0]
	assert.Equal(t, uint32(3), tile.ID)
	assert.Same(t, replacement, tile.Tileset)
	assert.False(t, tile.Nil)
	assert.False(t, tile.HorizontalFlip)
	assert.False(t, tile.VerticalFlip)
	assert.False(t, tile.DiagonalFlip)
	assert.Equal(t, uint32(23), tile.Tileset.FirstGID+tile.ID)

	// Empty cell stays empty.
	assert.True(t, layer.Tiles[1].Nil)

	// Tiles of the other tileset are left unchanged, including their local ID.
	otherTile := layer.Tiles[2]
	assert.Same(t, preserved, otherTile.Tileset)
	assert.Equal(t, uint32(0), otherTile.ID)
	assert.Equal(t, uint32(11), otherTile.Tileset.FirstGID+otherTile.ID)

	// Local 0 maps to local 2 -> GID 22.
	tile = layer.Tiles[3]
	assert.Equal(t, uint32(2), tile.ID)
	assert.Same(t, replacement, tile.Tileset)
	assert.Equal(t, uint32(22), tile.Tileset.FirstGID+tile.ID)

	// Horizontal + vertical flip flags must survive the remap while the bare
	// GID is rebuilt from the new firstgid: old GID 0xC0000002 -> 0xC0000017.
	flipped := layer.Tiles[4]
	assert.Equal(t, uint32(3), flipped.ID)
	assert.True(t, flipped.HorizontalFlip)
	assert.True(t, flipped.VerticalFlip)
	assert.False(t, flipped.DiagonalFlip)
	assert.Equal(t, uint32(23), flipped.Tileset.FirstGID+flipped.ID)

	// Local 2 maps to local 4 -> GID 24.
	tile = layer.Tiles[5]
	assert.Equal(t, uint32(4), tile.ID)
	assert.Same(t, replacement, tile.Tileset)
	assert.Equal(t, uint32(24), tile.Tileset.FirstGID+tile.ID)

	// Empty cell stays empty.
	assert.True(t, layer.Tiles[6].Nil)

	// Other tileset local 2 -> unchanged GID 13.
	otherTile = layer.Tiles[7]
	assert.Same(t, preserved, otherTile.Tileset)
	assert.Equal(t, uint32(2), otherTile.ID)
	assert.Equal(t, uint32(13), otherTile.Tileset.FirstGID+otherTile.ID)

	// Tile object: local 5 -> local 7 under firstgid 20, so GID 6 becomes 27.
	// Coordinates and other attributes are preserved.
	object := newMap.ObjectGroups[0].Objects[0]
	assert.Equal(t, uint32(27), object.GID)
	assert.Equal(t, "spawn", object.Name)
	assert.Equal(t, 10.5, object.X)
	assert.Equal(t, 20.25, object.Y)
	assert.Equal(t, 16.0, object.Width)
	assert.Equal(t, 16.0, object.Height)

	// Map properties survive.
	assert.Equal(t, "keep", newMap.Properties.GetString("mapProp"))

	// The original map is unchanged: old GIDs, tileset pointers and firstgid.
	assert.Equal(t, uint32(1), m.Tilesets[0].FirstGID)
	assert.Equal(t, "tileset-a", m.Tilesets[0].Name)
	original := m.Layers[0].Tiles[0]
	assert.Same(t, oldTileset, original.Tileset)
	assert.Equal(t, uint32(1), original.ID)
	assert.Equal(t, uint32(6), m.ObjectGroups[0].Objects[0].GID)
}

func TestReplaceTilesetOnLoadedTwoTilesetMap(t *testing.T) {
	// End-to-end check against the real racing map whose grass tileset has
	// firstgid 1 and whose asphalt-road tileset has firstgid 15.
	m, err := LoadFile(filepath.Join(GetAssetsDirectory(), "racing.tmx"))
	require.NoError(t, err)
	require.Len(t, m.Tilesets, 2)

	old := m.Tilesets[0]
	require.Equal(t, uint32(1), old.FirstGID)

	mapping := make(map[uint32]uint32, old.TileCount)
	for i := uint32(0); i < uint32(old.TileCount); i++ {
		mapping[i] = i
	}
	newTileset := &Tileset{
		Name: "grass-v2", FirstGID: 200, TileWidth: 128, TileHeight: 128,
		TileCount: old.TileCount, SourceLoaded: true,
	}

	newMap, err := m.ReplaceTileset(old, newTileset, mapping)
	require.NoError(t, err)

	// Tilesets stay sorted by FirstGID so TileGIDToTile keeps resolving GIDs.
	require.Equal(t, uint32(15), newMap.Tilesets[0].FirstGID)
	require.Equal(t, uint32(200), newMap.Tilesets[1].FirstGID)

	remappedCount, preservedCount := 0, 0
	for _, layer := range newMap.Layers {
		for _, tile := range layer.Tiles {
			if tile.Nil {
				continue
			}
			switch tile.Tileset.FirstGID {
			case 200:
				remappedCount++
			case 15:
				preservedCount++
			default:
				t.Fatalf("unexpected tileset firstgid %d", tile.Tileset.FirstGID)
			}
		}
	}
	assert.Greater(t, remappedCount, 0)
	assert.Greater(t, preservedCount, 0)

	// GID resolution works for both remapped and untouched tiles.
	resolved, err := newMap.TileGIDToTile(200)
	require.NoError(t, err)
	assert.Equal(t, "grass-v2", resolved.Tileset.Name)
	resolved, err = newMap.TileGIDToTile(101)
	require.NoError(t, err)
	assert.Equal(t, uint32(15), resolved.Tileset.FirstGID)

	// The loaded source map is fully intact.
	assert.Equal(t, uint32(1), m.Tilesets[0].FirstGID)
	assert.Equal(t, "kenny-racing-tileset-grass", m.Tilesets[0].Name)
}

func TestReplaceTilesetPreservesObjectFlipFlags(t *testing.T) {
	m := loadReplaceTestMap(t, replaceTilesetTestMap)
	// GID 0x80000006: horizontal flip on bare GID 6 (old tileset local 5).
	m.ObjectGroups[0].Objects[0].GID = tileHorizontalFlipMask | 6

	newMap, err := m.ReplaceTileset(m.Tilesets[0], newReplacementTileset(), replaceTestMapping())
	require.NoError(t, err)

	object := newMap.ObjectGroups[0].Objects[0]
	// Local 5 -> local 7, firstgid 20 -> bare 27, horizontal flip bit retained.
	assert.Equal(t, uint32(tileHorizontalFlipMask|27), object.GID)
	assert.Equal(t, 10.5, object.X)
	assert.Equal(t, 20.25, object.Y)

	// Source object GID is untouched.
	assert.Equal(t, uint32(tileHorizontalFlipMask|6), m.ObjectGroups[0].Objects[0].GID)
}

func TestReplaceTilesetPreservesDiagonalFlip(t *testing.T) {
	m := loadReplaceTestMap(t, replaceTilesetTestMap)
	// GID 0xA0000003: diagonal + horizontal flip bits on local 2 (bare GID 3).
	m.Layers[0].Tiles[5] = &LayerTile{
		ID:             2,
		Tileset:        m.Tilesets[0],
		DiagonalFlip:   true,
		HorizontalFlip: true,
	}

	newMap, err := m.ReplaceTileset(m.Tilesets[0], newReplacementTileset(), replaceTestMapping())
	require.NoError(t, err)

	remapped := newMap.Layers[0].Tiles[5]
	assert.Equal(t, uint32(4), remapped.ID)
	assert.True(t, remapped.DiagonalFlip)
	assert.True(t, remapped.HorizontalFlip)
	assert.False(t, remapped.VerticalFlip)
	assert.Equal(t, uint32(24), remapped.Tileset.FirstGID+remapped.ID)
}

func TestReplaceTilesetRemapsGroupLayers(t *testing.T) {
	m := loadReplaceTestMap(t, replaceTilesetGroupMap)

	newTileset := &Tileset{
		Name: "tileset-a2", FirstGID: 30, TileWidth: 16, TileHeight: 16,
		TileCount: 5, Columns: 5, SourceLoaded: true,
		Image: &Image{Source: "a2.png", Width: 80, Height: 16},
	}
	mapping := map[uint32]uint32{0: 1, 1: 2}

	newMap, err := m.ReplaceTileset(m.Tilesets[0], newTileset, mapping)
	require.NoError(t, err)
	require.Len(t, newMap.Groups, 1)
	installed := findTileset(t, newMap, 30)

	nested := newMap.Groups[0].Layers[0]
	require.Len(t, nested.Tiles, 2)
	assert.Equal(t, uint32(1), nested.Tiles[0].ID)
	assert.Same(t, installed, nested.Tiles[0].Tileset)
	assert.Equal(t, uint32(31), nested.Tiles[0].Tileset.FirstGID+nested.Tiles[0].ID)
	assert.Equal(t, uint32(2), nested.Tiles[1].ID)
	assert.Equal(t, uint32(32), nested.Tiles[1].Tileset.FirstGID+nested.Tiles[1].ID)
}

func TestReplaceTilesetOriginalMapUnchangedOnFailure(t *testing.T) {
	m := loadReplaceTestMap(t, replaceTilesetTestMap)
	originalFirstGID := m.Tilesets[0].FirstGID
	originalTile := *m.Layers[0].Tiles[0]

	conflicting := newReplacementTileset()
	// Range [20, 30) does not overlap tileset B [11, 15); force a conflict by
	// choosing a firstgid whose range collides with tileset B.
	conflicting.FirstGID = 12 // [12, 22) overlaps tileset B [11, 15)

	newMap, err := m.ReplaceTileset(m.Tilesets[0], conflicting, replaceTestMapping())
	assert.ErrorIs(t, err, ErrGIDRangeConflict)
	assert.Nil(t, newMap)

	// Nothing in the source map may have moved.
	assert.Equal(t, originalFirstGID, m.Tilesets[0].FirstGID)
	assert.Equal(t, originalTile, *m.Layers[0].Tiles[0])
	assert.Same(t, m.Tilesets[0], m.Layers[0].Tiles[0].Tileset)
}

func TestReplaceTilesetErrors(t *testing.T) {
	m := loadReplaceTestMap(t, replaceTilesetTestMap)
	oldTileset := m.Tilesets[0]

	t.Run("nil old tileset", func(t *testing.T) {
		newMap, err := m.ReplaceTileset(nil, newReplacementTileset(), replaceTestMapping())
		assert.ErrorIs(t, err, ErrNilTileset)
		assert.Nil(t, newMap)
	})

	t.Run("nil new tileset", func(t *testing.T) {
		newMap, err := m.ReplaceTileset(oldTileset, nil, replaceTestMapping())
		assert.ErrorIs(t, err, ErrNilTileset)
		assert.Nil(t, newMap)
	})

	t.Run("nil mapping", func(t *testing.T) {
		newMap, err := m.ReplaceTileset(oldTileset, newReplacementTileset(), nil)
		assert.ErrorIs(t, err, ErrNilTileMapping)
		assert.Nil(t, newMap)
	})

	t.Run("tileset not referenced by map", func(t *testing.T) {
		foreign := &Tileset{Name: "foreign", FirstGID: 99, TileCount: 10}
		newMap, err := m.ReplaceTileset(foreign, newReplacementTileset(), replaceTestMapping())
		assert.ErrorIs(t, err, ErrTilesetNotInMap)
		assert.Nil(t, newMap)
	})

	t.Run("source local id out of range", func(t *testing.T) {
		mapping := map[uint32]uint32{99: 1}
		newMap, err := m.ReplaceTileset(oldTileset, newReplacementTileset(), mapping)
		assert.ErrorIs(t, err, ErrTileIDOutOfRange)
		assert.Nil(t, newMap)
	})

	t.Run("target local id out of range", func(t *testing.T) {
		mapping := map[uint32]uint32{0: 99}
		newMap, err := m.ReplaceTileset(oldTileset, newReplacementTileset(), mapping)
		assert.ErrorIs(t, err, ErrTileIDOutOfRange)
		assert.Nil(t, newMap)
	})

	t.Run("duplicate target local id", func(t *testing.T) {
		mapping := map[uint32]uint32{0: 5, 1: 5}
		newMap, err := m.ReplaceTileset(oldTileset, newReplacementTileset(), mapping)
		assert.ErrorIs(t, err, ErrDuplicateTileMapping)
		assert.Nil(t, newMap)
	})

	t.Run("gid range conflict", func(t *testing.T) {
		conflicting := newReplacementTileset()
		conflicting.FirstGID = 14 // [14, 24) overlaps tileset B [11, 15)
		newMap, err := m.ReplaceTileset(oldTileset, conflicting, replaceTestMapping())
		assert.ErrorIs(t, err, ErrGIDRangeConflict)
		assert.Nil(t, newMap)
	})

	t.Run("missing mapping for referenced layer tile", func(t *testing.T) {
		// The layer references local 2 (GID 3) but the mapping omits it.
		mapping := map[uint32]uint32{0: 2, 1: 3, 5: 7}
		newMap, err := m.ReplaceTileset(oldTileset, newReplacementTileset(), mapping)
		assert.ErrorIs(t, err, ErrTileIDMappingMissing)
		assert.Nil(t, newMap)
	})

	t.Run("missing mapping for tile object", func(t *testing.T) {
		// Layer tiles covered, but the object references local 5 (GID 6).
		mapping := map[uint32]uint32{0: 2, 1: 3, 2: 4}
		newMap, err := m.ReplaceTileset(oldTileset, newReplacementTileset(), mapping)
		assert.ErrorIs(t, err, ErrTileIDMappingMissing)
		assert.Nil(t, newMap)
	})
}

func TestReplaceTilesetReturnsIndependentMap(t *testing.T) {
	m := loadReplaceTestMap(t, replaceTilesetTestMap)

	newMap, err := m.ReplaceTileset(m.Tilesets[0], newReplacementTileset(), replaceTestMapping())
	require.NoError(t, err)

	// Mutating the result must never reach the original map.
	newMap.Layers[0].Name = "changed"
	newMap.Layers[0].Tiles[0].ID = 42
	newMap.Tilesets[0].Name = "mutated"
	newMap.ObjectGroups[0].Objects[0].GID = 999
	if newMap.Properties != nil {
		(*newMap.Properties)[0].Value = "changed"
	}

	assert.Equal(t, "ground", m.Layers[0].Name)
	assert.Equal(t, uint32(1), m.Layers[0].Tiles[0].ID)
	assert.Equal(t, "tileset-a", m.Tilesets[0].Name)
	assert.Equal(t, uint32(6), m.ObjectGroups[0].Objects[0].GID)
	assert.Equal(t, "keep", m.Properties.GetString("mapProp"))

	// The new tileset argument itself is copied, so later caller mutations do
	// not leak into the returned map either.
	newTileset := newReplacementTileset()
	result, err := m.ReplaceTileset(m.Tilesets[0], newTileset, replaceTestMapping())
	require.NoError(t, err)
	newTileset.Name = "caller-mutated"
	assert.Equal(t, "tileset-a2", findTileset(t, result, 20).Name)
}
