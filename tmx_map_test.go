package tiled

import (
	"bytes"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
)

// gidTestMap returns a map with an atlas tileset (firstgid=1, tilecount=2)
// and an image collection tileset (firstgid=10, sparse local IDs 0 and 3).
func gidTestMap() *Map {
	return &Map{
		Tilesets: []*Tileset{
			{
				FirstGID:   1,
				Name:       "atlas",
				TileWidth:  32,
				TileHeight: 32,
				TileCount:  2,
				Columns:    2,
				Image:      &Image{Source: "atlas.png", Width: 64, Height: 32},
			},
			{
				FirstGID:   10,
				Name:       "collection",
				TileWidth:  32,
				TileHeight: 32,
				TileCount:  2,
				Tiles: []*TilesetTile{
					{ID: 0, Image: &Image{Source: "a.png", Width: 32, Height: 32}},
					{ID: 3, Image: &Image{Source: "b.png", Width: 32, Height: 32}},
				},
			},
		},
	}
}

func TestTileGIDToTile(t *testing.T) {
	t.Run("Empty GID", func(t *testing.T) {
		tile, err := gidTestMap().TileGIDToTile(0)
		assert.NoError(t, err)
		assert.Equal(t, NilLayerTile, tile)
		assert.True(t, tile.IsNil())
	})

	t.Run("Atlas tiles", func(t *testing.T) {
		m := gidTestMap()

		tile, err := m.TileGIDToTile(1)
		assert.NoError(t, err)
		assert.Equal(t, uint32(0), tile.ID)
		assert.Equal(t, "atlas", tile.Tileset.Name)

		tile, err = m.TileGIDToTile(2)
		assert.NoError(t, err)
		assert.Equal(t, uint32(1), tile.ID)
	})

	t.Run("Atlas GID out of range", func(t *testing.T) {
		m := gidTestMap()

		// GID 3 is past tilecount=2 and before the next tileset.
		_, err := m.TileGIDToTile(3)
		assert.ErrorIs(t, err, ErrInvalidTileGID)

		// GID 99 must not resolve to local ID 98 of the atlas tileset.
		_, err = m.TileGIDToTile(99)
		assert.ErrorIs(t, err, ErrInvalidTileGID)
	})

	t.Run("Image collection sparse IDs", func(t *testing.T) {
		m := gidTestMap()

		// Local ID 0 exists.
		tile, err := m.TileGIDToTile(10)
		assert.NoError(t, err)
		assert.Equal(t, uint32(0), tile.ID)
		assert.Equal(t, "collection", tile.Tileset.Name)

		// Local ID 1 does not exist in the collection.
		_, err = m.TileGIDToTile(11)
		assert.ErrorIs(t, err, ErrInvalidTileGID)

		// Local ID 3 exists even though tilecount is 2.
		tile, err = m.TileGIDToTile(13)
		assert.NoError(t, err)
		assert.Equal(t, uint32(3), tile.ID)
	})

	t.Run("GID below all tilesets", func(t *testing.T) {
		m := &Map{Tilesets: []*Tileset{{FirstGID: 5, TileCount: 1, Image: &Image{}}}}

		_, err := m.TileGIDToTile(1)
		assert.ErrorIs(t, err, ErrInvalidTileGID)
	})

	t.Run("Flip flags", func(t *testing.T) {
		m := gidTestMap()

		gid := uint32(1) | tileHorizontalFlipMask | tileVerticalFlipMask | tileDiagonalFlipMask
		tile, err := m.TileGIDToTile(gid)
		assert.NoError(t, err)
		assert.Equal(t, uint32(0), tile.ID)
		assert.True(t, tile.HorizontalFlip)
		assert.True(t, tile.VerticalFlip)
		assert.True(t, tile.DiagonalFlip)

		// Flip flags must not affect validity checks.
		gid = uint32(99) | tileHorizontalFlipMask
		_, err = m.TileGIDToTile(gid)
		assert.ErrorIs(t, err, ErrInvalidTileGID)
	})
}

const gidTestMapXMLHeader = `<?xml version="1.0" encoding="UTF-8"?>
<map version="1.2" tiledversion="1.2.1" orientation="orthogonal" renderorder="right-down" width="2" height="1" tilewidth="32" tileheight="32" infinite="0" nextlayerid="10" nextobjectid="10">
 <tileset firstgid="1" name="atlas" tilewidth="32" tileheight="32" tilecount="2" columns="2">
  <image source="atlas.png" width="64" height="32"/>
 </tileset>
`

func TestLoadMapInvalidGID(t *testing.T) {
	tcs := []struct {
		name string
		body string
	}{
		{
			name: "Tile layer",
			body: ` <layer id="1" name="Tile Layer 1" width="2" height="1">
  <data encoding="csv">1,99</data>
 </layer>
</map>`,
		},
		{
			name: "Tile layer in group",
			body: ` <group id="2" name="group">
  <layer id="1" name="Tile Layer 1" width="2" height="1">
   <data encoding="csv">1,99</data>
  </layer>
 </group>
</map>`,
		},
		{
			name: "Tile object",
			body: ` <objectgroup id="3" name="Object Layer 1">
  <object id="1" gid="99" x="0" y="0" width="32" height="32"/>
 </objectgroup>
</map>`,
		},
		{
			name: "Tile object in group",
			body: ` <group id="4" name="group">
  <objectgroup id="3" name="Object Layer 1">
   <object id="1" gid="99" x="0" y="0" width="32" height="32"/>
  </objectgroup>
 </group>
</map>`,
		},
	}

	for _, tc := range tcs {
		t.Run(tc.name, func(t *testing.T) {
			r := bytes.NewBufferString(gidTestMapXMLHeader + tc.body)
			m, err := LoadReader(GetAssetsDirectory(), r)

			assert.Nil(t, m)
			if assert.Error(t, err) {
				assert.True(t, errors.Is(err, ErrInvalidTileGID), "expected ErrInvalidTileGID, got: %v", err)
			}
		})
	}
}

func TestLoadMapValidGIDs(t *testing.T) {
	r := bytes.NewBufferString(gidTestMapXMLHeader + ` <layer id="1" name="Tile Layer 1" width="2" height="1">
  <data encoding="csv">1,2147483650</data>
 </layer>
 <objectgroup id="3" name="Object Layer 1">
  <object id="1" gid="2" x="0" y="0" width="32" height="32"/>
 </objectgroup>
</map>`)
	m, err := LoadReader(GetAssetsDirectory(), r)

	assert.NoError(t, err)
	assert.NotNil(t, m)
	if assert.Len(t, m.Layers, 1) && assert.Len(t, m.Layers[0].Tiles, 2) {
		assert.Equal(t, uint32(0), m.Layers[0].Tiles[0].ID)
		// 2147483650 = GID 2 with the horizontal flip flag set.
		assert.Equal(t, uint32(1), m.Layers[0].Tiles[1].ID)
		assert.True(t, m.Layers[0].Tiles[1].HorizontalFlip)
	}
}

func TestLoadMapInvalidGIDExternalTileset(t *testing.T) {
	mapFS := fstest.MapFS{
		"maps/tilesets/atlas.tsx": &fstest.MapFile{Data: []byte(`<?xml version="1.0" encoding="UTF-8"?>
<tileset version="1.2" tiledversion="1.2.1" name="atlas" tilewidth="32" tileheight="32" tilecount="2" columns="2">
 <image source="atlas.png" width="64" height="32"/>
</tileset>`)},
	}

	r := bytes.NewBufferString(`<?xml version="1.0" encoding="UTF-8"?>
<map version="1.2" tiledversion="1.2.1" orientation="orthogonal" renderorder="right-down" width="2" height="1" tilewidth="32" tileheight="32" infinite="0" nextlayerid="2" nextobjectid="1">
 <tileset firstgid="1" source="tilesets/atlas.tsx"/>
 <layer id="1" name="Tile Layer 1" width="2" height="1">
  <data encoding="csv">1,99</data>
 </layer>
</map>`)
	m, err := LoadReader("maps", r, WithFileSystem(mapFS))

	assert.Nil(t, m)
	if assert.Error(t, err) {
		assert.True(t, errors.Is(err, ErrInvalidTileGID), "expected ErrInvalidTileGID, got: %v", err)
	}
}
