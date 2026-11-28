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
	"bytes"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// validMapXML is a small legal map with an embedded two-tile tileset, a tile
// layer using both tiles plus the empty GID 0 and an object layer containing
// a tile object and a plain object.
const validMapXML = `<?xml version="1.0" encoding="UTF-8"?>
<map version="1.10" tiledversion="1.10.0" orientation="orthogonal" renderorder="right-down" width="4" height="2" tilewidth="16" tileheight="16" infinite="0" nextlayerid="4" nextobjectid="4">
 <tileset firstgid="1" name="two-tiles" tilewidth="16" tileheight="16" tilecount="2" columns="2">
  <image source="tiles.png" width="32" height="16"/>
 </tileset>
 <layer id="1" name="Tile Layer 1" width="4" height="2">
  <data encoding="csv">
1,2,0,2,
0,0,0,1
</data>
 </layer>
 <objectgroup id="2" name="Objects">
  <object id="1" gid="2" x="0" y="0" width="16" height="16"/>
  <object id="2" x="32" y="32" width="8" height="8"/>
 </objectgroup>
</map>`

func loadMap(t *testing.T, xmlData string) *Map {
	t.Helper()
	m, err := LoadReader(GetAssetsDirectory(), bytes.NewBufferString(xmlData))
	require.NoError(t, err)
	require.NotNil(t, m)
	return m
}

func TestValidateValidMapIsClean(t *testing.T) {
	m := loadMap(t, validMapXML)

	diags := m.Validate()
	assert.Empty(t, diags, "a legal map must have no diagnostics: %v", diags)
	assert.Equal(t, "", diags.Error())
}

func TestValidateExistingAssetsAreClean(t *testing.T) {
	for _, name := range []string{
		"test.tmx",
		"test2.tmx",
		"test3.tmx",
		"groups.tmx",
		"font.tmx",
		"imagelayer.tmx",
		"racing.tmx",
		"test_tileobject.tmx",
		"test_wangsets_map.tmx",
		"test_wangsets_w_properties_map.tmx",
		"test_render_objects.tmx",
	} {
		t.Run(name, func(t *testing.T) {
			m, err := LoadFile(filepath.Join(GetAssetsDirectory(), name))
			require.NoError(t, err)
			assert.Empty(t, m.Validate(), "asset %q must validate without diagnostics", name)
		})
	}
}

// TestValidateTileLayerOutOfRange covers the required case: a tileset that
// only defines local tiles 0 and 1 must reject GID 3.
func TestValidateTileLayerOutOfRange(t *testing.T) {
	xmlData := `<?xml version="1.0" encoding="UTF-8"?>
<map version="1.10" tiledversion="1.10.0" orientation="orthogonal" renderorder="right-down" width="2" height="2" tilewidth="16" tileheight="16" infinite="0" nextlayerid="2" nextobjectid="2">
 <tileset firstgid="1" name="two-tiles" tilewidth="16" tileheight="16" tilecount="2" columns="2">
  <image source="tiles.png" width="32" height="16"/>
 </tileset>
 <layer id="1" name="Tile Layer 1" width="2" height="2">
  <data encoding="csv">
1,3,
2,0
</data>
 </layer>
</map>`
	m := loadMap(t, xmlData)

	diags := m.Validate()
	require.Len(t, diags, 1)

	d := diags[0]
	assert.Equal(t, DiagnosticTileOutOfRange, d.Kind)
	assert.Equal(t, "Tile Layer 1", d.LayerName)
	assert.Equal(t, uint32(1), d.LayerID)
	assert.Equal(t, "two-tiles", d.TilesetName)
	assert.Equal(t, 0, d.TilesetIndex)
	assert.Equal(t, uint32(3), d.BareGID)
	assert.Equal(t, uint32(2), d.TileID)
	assert.Equal(t, 1, d.X)
	assert.Equal(t, 0, d.Y)
	assert.NotEmpty(t, d.Message)
}

// TestValidateAllIndependentProblemsAreReported requires that a broken
// animation frame and an out of range tile GID are both reported in a single
// Validate call.
func TestValidateAllIndependentProblemsAreReported(t *testing.T) {
	xmlData := `<?xml version="1.0" encoding="UTF-8"?>
<map version="1.10" tiledversion="1.10.0" orientation="orthogonal" renderorder="right-down" width="2" height="1" tilewidth="16" tileheight="16" infinite="0" nextlayerid="2" nextobjectid="2">
 <tileset firstgid="1" name="two-tiles" tilewidth="16" tileheight="16" tilecount="2" columns="2">
  <image source="tiles.png" width="32" height="16"/>
  <tile id="0">
   <animation>
    <frame tileid="9" duration="100"/>
   </animation>
  </tile>
 </tileset>
 <layer id="1" name="Tile Layer 1" width="2" height="1">
  <data encoding="csv">
1,3
</data>
 </layer>
</map>`
	m := loadMap(t, xmlData)

	diags := m.Validate()
	require.Len(t, diags, 2, "both the bad GID and the bad animation frame must be reported")

	kinds := map[DiagnosticKind]bool{}
	for _, d := range diags {
		kinds[d.Kind] = true
	}
	assert.True(t, kinds[DiagnosticTileOutOfRange])
	assert.True(t, kinds[DiagnosticAnimationFrameOutOfRange])

	var frame *Diagnostic
	for _, d := range diags {
		if d.Kind == DiagnosticAnimationFrameOutOfRange {
			frame = d
		}
	}
	require.NotNil(t, frame)
	assert.Equal(t, "two-tiles", frame.TilesetName)
	assert.Equal(t, 0, frame.TilesetIndex)
	assert.Equal(t, uint32(9), frame.TileID)
	assert.Equal(t, 0, frame.Frame)
}

func TestValidateUnknownTilesetGID(t *testing.T) {
	// A bare GID below the first tileset FirstGID can only be constructed
	// manually, since LoadFile rejects it during decoding.
	m := loadMap(t, validMapXML)
	m.Layers[0].Tiles[0] = &LayerTile{ID: 5, Nil: false}

	diags := m.Validate()
	require.Len(t, diags, 1)
	d := diags[0]
	assert.Equal(t, DiagnosticUnknownTileset, d.Kind)
	assert.Equal(t, uint32(5), d.BareGID)
	assert.Equal(t, "Tile Layer 1", d.LayerName)
	assert.Equal(t, 0, d.X)
	assert.Equal(t, 0, d.Y)
	assert.Equal(t, -1, d.TilesetIndex)
}

func TestValidateFlipBitsAreLegal(t *testing.T) {
	// GID with all three Tiled flip bits set; the bare GID 2 is in range.
	const flipped = uint32(2) | 0x80000000 | 0x40000000 | 0x20000000
	m := loadMap(t, validMapXML)
	m.Layers[0].Tiles[0] = &LayerTile{
		ID:             1,
		Tileset:        m.Tilesets[0],
		HorizontalFlip: true,
		VerticalFlip:   true,
		DiagonalFlip:   true,
	}

	diags := m.Validate()
	assert.Empty(t, diags)

	// Flip bits must also be stripped when checking an otherwise invalid GID.
	m.Layers[0].Tiles[0] = &LayerTile{
		ID:             42,
		Tileset:        m.Tilesets[0],
		HorizontalFlip: true,
	}
	diags = m.Validate()
	require.Len(t, diags, 1)
	assert.Equal(t, DiagnosticTileOutOfRange, diags[0].Kind)
	// Flip bits are stripped for the lookup but preserved on the raw GID.
	assert.Equal(t, uint32(43), diags[0].BareGID)
	assert.Equal(t, uint32(43)|0x80000000, diags[0].GID)
}

func TestValidateSparseTileIDIsLegal(t *testing.T) {
	// The tileset has no explicit <tile> elements, but Tiled still considers
	// every local ID below tilecount a valid cell.
	xmlData := `<?xml version="1.0" encoding="UTF-8"?>
<map version="1.10" tiledversion="1.10.0" orientation="orthogonal" renderorder="right-down" width="1" height="1" tilewidth="16" tileheight="16" infinite="0" nextlayerid="2" nextobjectid="2">
 <tileset firstgid="1" name="sparse" tilewidth="16" tileheight="16" tilecount="16" columns="4">
  <image source="tiles.png" width="64" height="64"/>
  <tile id="3"/>
 </tileset>
 <layer id="1" name="Tile Layer 1" width="1" height="1">
  <data encoding="csv">
15
</data>
 </layer>
</map>`
	m := loadMap(t, xmlData)

	assert.Empty(t, m.Validate())
}

func TestValidateObjectGroupGIDAndTemplate(t *testing.T) {
	xmlData := `<?xml version="1.0" encoding="UTF-8"?>
<map version="1.10" tiledversion="1.10.0" orientation="orthogonal" renderorder="right-down" width="4" height="4" tilewidth="16" tileheight="16" infinite="0" nextlayerid="2" nextobjectid="4">
 <tileset firstgid="1" name="two-tiles" tilewidth="16" tileheight="16" tilecount="2" columns="2">
  <image source="tiles.png" width="32" height="16"/>
 </tileset>
 <objectgroup id="1" name="Objects">
  <object id="1" gid="3" x="0" y="0" width="16" height="16"/>
  <object id="2" x="8" y="8" width="4" height="4"/>
 </objectgroup>
</map>`
	m := loadMap(t, xmlData)

	diags := m.Validate()
	require.Len(t, diags, 1)
	d := diags[0]
	assert.Equal(t, DiagnosticTileOutOfRange, d.Kind)
	assert.Equal(t, "Objects", d.LayerName)
	assert.Equal(t, uint32(1), d.LayerID)
	assert.Equal(t, uint32(1), d.ObjectID)
	assert.Equal(t, "", d.ObjectName)
	assert.Equal(t, uint32(3), d.BareGID)
	assert.Equal(t, "two-tiles", d.TilesetName)
}

func TestValidateUnresolvedTemplate(t *testing.T) {
	m := loadMap(t, validMapXML)
	m.ObjectGroups[0].Objects[1].TemplateSource = "templates/missing.tx"
	m.ObjectGroups[0].Objects[1].TemplateLoaded = false
	m.ObjectGroups[0].Objects[1].Template = nil

	diags := m.Validate()
	require.Len(t, diags, 1)
	d := diags[0]
	assert.Equal(t, DiagnosticTemplateUnresolved, d.Kind)
	assert.Equal(t, "templates/missing.tx", d.TemplateSource)
	assert.Equal(t, uint32(2), d.ObjectID)
	assert.Equal(t, "Objects", d.LayerName)
}

func TestValidateGroupedLayersAreWalked(t *testing.T) {
	xmlData := `<?xml version="1.0" encoding="UTF-8"?>
<map version="1.10" tiledversion="1.10.0" orientation="orthogonal" renderorder="right-down" width="2" height="1" tilewidth="16" tileheight="16" infinite="0" nextlayerid="3" nextobjectid="3">
 <tileset firstgid="1" name="two-tiles" tilewidth="16" tileheight="16" tilecount="2" columns="2">
  <image source="tiles.png" width="32" height="16"/>
 </tileset>
 <group id="1" name="Group">
  <layer id="2" name="Nested Layer" width="2" height="1">
   <data encoding="csv">
1,9
</data>
  </layer>
 </group>
</map>`
	m := loadMap(t, xmlData)

	diags := m.Validate()
	require.Len(t, diags, 1)
	assert.Equal(t, DiagnosticTileOutOfRange, diags[0].Kind)
	assert.Equal(t, "Nested Layer", diags[0].LayerName)
	assert.Equal(t, uint32(2), diags[0].LayerID)
	assert.Equal(t, 1, diags[0].X)
	assert.Equal(t, 0, diags[0].Y)
}

func TestValidateOrderingIsStable(t *testing.T) {
	xmlData := `<?xml version="1.0" encoding="UTF-8"?>
<map version="1.10" tiledversion="1.10.0" orientation="orthogonal" renderorder="right-down" width="3" height="2" tilewidth="16" tileheight="16" infinite="0" nextlayerid="3" nextobjectid="3">
 <tileset firstgid="1" name="two-tiles" tilewidth="16" tileheight="16" tilecount="2" columns="2">
  <image source="tiles.png" width="32" height="16"/>
 </tileset>
 <layer id="1" name="Tile Layer 1" width="3" height="2">
  <data encoding="csv">
7,1,7,
7,7,1
</data>
 </layer>
 <objectgroup id="2" name="Objects">
  <object id="1" gid="9" x="0" y="0" width="16" height="16"/>
 </objectgroup>
</map>`
	m := loadMap(t, xmlData)

	first := m.Validate()
	second := m.Validate()
	require.Len(t, first, 5)

	for i := range first {
		assert.Equal(t, first[i].Kind, second[i].Kind)
		assert.Equal(t, first[i].Message, second[i].Message)
	}

	// Layer cells are ordered row by row, and the layer (id=1) precedes the
	// object layer (id=2).
	var layerCells []*Diagnostic
	for _, d := range first {
		if d.LayerID == 1 {
			layerCells = append(layerCells, d)
		}
	}
	require.Len(t, layerCells, 4)
	assert.Equal(t, [][2]int{{0, 0}, {2, 0}, {0, 1}, {1, 1}}, [][2]int{
		{layerCells[0].X, layerCells[0].Y},
		{layerCells[1].X, layerCells[1].Y},
		{layerCells[2].X, layerCells[2].Y},
		{layerCells[3].X, layerCells[3].Y},
	})
	assert.Equal(t, uint32(2), first[4].LayerID)
}

func TestValidateDoesNotMutateMap(t *testing.T) {
	xmlData := `<?xml version="1.0" encoding="UTF-8"?>
<map version="1.10" tiledversion="1.10.0" orientation="orthogonal" renderorder="right-down" width="1" height="1" tilewidth="16" tileheight="16" infinite="0" nextlayerid="2" nextobjectid="2">
 <tileset firstgid="1" name="two-tiles" tilewidth="16" tileheight="16" tilecount="2" columns="2">
  <image source="tiles.png" width="32" height="16"/>
 </tileset>
 <layer id="1" name="Tile Layer 1" width="1" height="1">
  <data encoding="csv">
3
</data>
 </layer>
</map>`
	m := loadMap(t, xmlData)
	require.True(t, m.Tilesets[0].SourceLoaded)

	before := *m.Tilesets[0]
	diags := m.Validate()
	require.NotEmpty(t, diags)
	assert.Equal(t, before, *m.Tilesets[0], "Validate must not mutate the map")

	// Calling TileGIDToTile afterwards still behaves exactly as before.
	tile, err := m.TileGIDToTile(1)
	require.NoError(t, err)
	assert.False(t, tile.Nil)
}

func TestValidateAnimationInTemplateTileset(t *testing.T) {
	m := loadMap(t, validMapXML)
	templateTileset := &Tileset{
		// A distinct pointer and FirstGID outside the map tileset range: it is
		// referenced only by the template.
		Name:      "template-tileset",
		FirstGID:  100,
		TileCount: 2,
		Columns:   2,
		Tiles: []*TilesetTile{
			{
				ID: 0,
				Animation: []*AnimationFrame{
					{TileID: 7, Duration: 200},
				},
			},
		},
	}
	m.ObjectGroups[0].Objects[1].TemplateSource = "templates/thing.tx"
	m.ObjectGroups[0].Objects[1].TemplateLoaded = true
	m.ObjectGroups[0].Objects[1].Template = &Template{
		Tileset: templateTileset,
		Object:  &Object{ID: 99},
	}

	diags := m.Validate()
	require.Len(t, diags, 1)
	d := diags[0]
	assert.Equal(t, DiagnosticAnimationFrameOutOfRange, d.Kind)
	assert.Equal(t, "template-tileset", d.TilesetName)
	assert.Equal(t, -1, d.TilesetIndex, "template tilesets are not part of Map.Tilesets")
	assert.Equal(t, uint32(7), d.TileID)
}
