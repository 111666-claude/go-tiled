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

// deepCopy creates a fully independent copy of the map. Slices, maps and
// nested pointers are duplicated; only unexported loader state is shared so
// external resources (tileset images, templates) can still be resolved.
func (m *Map) deepCopy() *Map {
	// Map every original tileset pointer to its independent copy so that
	// LayerTile entries keep referring to the tilesets of the new map.
	tilesetByOld := make(map[*Tileset]*Tileset, len(m.Tilesets))
	newTilesets := make([]*Tileset, len(m.Tilesets))
	for i, tileset := range m.Tilesets {
		copied := copyTileset(tileset)
		tilesetByOld[tileset] = copied
		newTilesets[i] = copied
	}

	newMap := &Map{
		loader:          m.loader,
		baseDir:         m.baseDir,
		Version:         m.Version,
		TiledVersion:    m.TiledVersion,
		Class:           m.Class,
		Orientation:     m.Orientation,
		RenderOrder:     m.RenderOrder,
		Width:           m.Width,
		Height:          m.Height,
		TileWidth:       m.TileWidth,
		TileHeight:      m.TileHeight,
		HexSideLength:   m.HexSideLength,
		StaggerAxis:     m.StaggerAxis,
		StaggerIndex:    m.StaggerIndex,
		BackgroundColor: copyHexColor(m.BackgroundColor),
		NextObjectID:    m.NextObjectID,
		Properties:      copyPropertiesPointer(m.Properties),
		Tilesets:        newTilesets,
		Layers:          make([]*Layer, len(m.Layers)),
		ObjectGroups:    copyObjectGroups(m.ObjectGroups),
		ImageLayers:     copyImageLayers(m.ImageLayers),
		Groups:          make([]*Group, len(m.Groups)),
	}

	for i, layer := range m.Layers {
		newMap.Layers[i] = copyLayer(layer, newMap, tilesetByOld)
	}
	for i, group := range m.Groups {
		newMap.Groups[i] = copyGroup(group, newMap, tilesetByOld)
	}

	return newMap
}

func copySlice[T any](values []T, copyFn func(T) T) []T {
	if values == nil {
		return nil
	}
	result := make([]T, len(values))
	for i, value := range values {
		result[i] = copyFn(value)
	}
	return result
}

func copyPointer[T any](value *T, copyFn func(*T) *T) *T {
	if value == nil {
		return nil
	}
	return copyFn(value)
}

func copyHexColor(color *HexColor) *HexColor {
	if color == nil {
		return nil
	}
	duplicate := *color
	return &duplicate
}

func copyProperties(properties Properties) Properties {
	return copySlice(properties, func(property *Property) *Property {
		if property == nil {
			return nil
		}
		duplicate := *property
		return &duplicate
	})
}

func copyPropertiesPointer(properties *Properties) *Properties {
	if properties == nil {
		return nil
	}
	copied := copyProperties(*properties)
	return &copied
}

func copyData(data *Data) *Data {
	if data == nil {
		return nil
	}
	duplicate := &Data{
		Encoding:    data.Encoding,
		Compression: data.Compression,
		RawData:     append([]byte(nil), data.RawData...),
		DataTiles: copySlice(data.DataTiles, func(tile *DataTile) *DataTile {
			if tile == nil {
				return nil
			}
			duplicate := *tile
			return &duplicate
		}),
	}
	return duplicate
}

func copyImage(image *Image) *Image {
	if image == nil {
		return nil
	}
	return &Image{
		Format: image.Format,
		Source: image.Source,
		Trans:  copyHexColor(image.Trans),
		Width:  image.Width,
		Height: image.Height,
		Data:   copyData(image.Data),
	}
}

func copyTileOffset(offset *TilesetTileOffset) *TilesetTileOffset {
	return copyPointer(offset, func(value *TilesetTileOffset) *TilesetTileOffset {
		duplicate := *value
		return &duplicate
	})
}

func copyTerrains(terrains []*Terrain) []*Terrain {
	return copySlice(terrains, func(terrain *Terrain) *Terrain {
		if terrain == nil {
			return nil
		}
		return &Terrain{
			Name:       terrain.Name,
			Tile:       terrain.Tile,
			Properties: copyProperties(terrain.Properties),
		}
	})
}

func copyAnimationFrames(frames []*AnimationFrame) []*AnimationFrame {
	return copySlice(frames, func(frame *AnimationFrame) *AnimationFrame {
		if frame == nil {
			return nil
		}
		duplicate := *frame
		return &duplicate
	})
}

func copyTilesetTiles(tiles []*TilesetTile) []*TilesetTile {
	return copySlice(tiles, func(tile *TilesetTile) *TilesetTile {
		if tile == nil {
			return nil
		}
		return &TilesetTile{
			ID:           tile.ID,
			Type:         tile.Type,
			Class:        tile.Class,
			X:            tile.X,
			Y:            tile.Y,
			Width:        tile.Width,
			Height:       tile.Height,
			Terrain:      tile.Terrain,
			Probability:  tile.Probability,
			Properties:   copyProperties(tile.Properties),
			Image:        copyImage(tile.Image),
			ObjectGroups: copyObjectGroups(tile.ObjectGroups),
			Animation:    copyAnimationFrames(tile.Animation),
		}
	})
}

func copyWangSets(sets WangSets) WangSets {
	return copySlice(sets, func(set *WangSet) *WangSet {
		if set == nil {
			return nil
		}
		return &WangSet{
			Name:   set.Name,
			Class:  set.Class,
			Type:   set.Type,
			TileID: set.TileID,
			WangColors: copySlice(set.WangColors, func(color *WangColor) *WangColor {
				if color == nil {
					return nil
				}
				duplicate := *color
				return &duplicate
			}),
			WangTiles: copySlice(set.WangTiles, func(tile *WangTile) *WangTile {
				if tile == nil {
					return nil
				}
				duplicate := *tile
				return &duplicate
			}),
		}
	})
}

func copyTileset(tileset *Tileset) *Tileset {
	if tileset == nil {
		return nil
	}
	return &Tileset{
		baseDir:      tileset.baseDir,
		Version:      tileset.Version,
		TiledVersion: tileset.TiledVersion,
		FirstGID:     tileset.FirstGID,
		Source:       tileset.Source,
		SourceLoaded: tileset.SourceLoaded,
		Name:         tileset.Name,
		Class:        tileset.Class,
		TileWidth:    tileset.TileWidth,
		TileHeight:   tileset.TileHeight,
		Spacing:      tileset.Spacing,
		Margin:       tileset.Margin,
		TileCount:    tileset.TileCount,
		Columns:      tileset.Columns,
		TileOffset:   copyTileOffset(tileset.TileOffset),
		Properties:   copyProperties(tileset.Properties),
		Image:        copyImage(tileset.Image),
		TerrainTypes: copyTerrains(tileset.TerrainTypes),
		Tiles:        copyTilesetTiles(tileset.Tiles),
		WangSets:     copyWangSets(tileset.WangSets),
	}
}

func copyLayerTiles(tiles []*LayerTile, tilesetByOld map[*Tileset]*Tileset) []*LayerTile {
	return copySlice(tiles, func(tile *LayerTile) *LayerTile {
		// The shared nil sentinel and nil entries are kept as-is, everything
		// else gets an independent entry so remapping cannot leak back.
		if tile == nil || tile.Nil {
			return tile
		}
		return &LayerTile{
			ID:             tile.ID,
			Tileset:        tilesetByOld[tile.Tileset],
			HorizontalFlip: tile.HorizontalFlip,
			VerticalFlip:   tile.VerticalFlip,
			DiagonalFlip:   tile.DiagonalFlip,
			Nil:            tile.Nil,
		}
	})
}

func copyLayer(layer *Layer, m *Map, tilesetByOld map[*Tileset]*Tileset) *Layer {
	if layer == nil {
		return nil
	}
	return &Layer{
		_map:       m,
		ID:         layer.ID,
		Name:       layer.Name,
		Class:      layer.Class,
		Opacity:    layer.Opacity,
		Visible:    layer.Visible,
		OffsetX:    layer.OffsetX,
		OffsetY:    layer.OffsetY,
		ParallaxX:  layer.ParallaxX,
		ParallaxY:  layer.ParallaxY,
		Properties: copyProperties(layer.Properties),
		Tiles:      copyLayerTiles(layer.Tiles, tilesetByOld),
		data:       nil,
		empty:      layer.empty,
	}
}

func copyText(text *Text) *Text {
	return copyPointer(text, func(value *Text) *Text {
		return &Text{
			Text:          value.Text,
			FontFamily:    value.FontFamily,
			Size:          value.Size,
			Wrap:          value.Wrap,
			Color:         copyHexColor(value.Color),
			Bold:          value.Bold,
			Italic:        value.Italic,
			Underline:     value.Underline,
			Strikethrough: value.Strikethrough,
			Kerning:       value.Kerning,
			HAlign:        value.HAlign,
			VAlign:        value.VAlign,
		}
	})
}

func copyPoints(points Points) Points {
	return copySlice(points, func(point *Point) *Point {
		if point == nil {
			return nil
		}
		duplicate := *point
		return &duplicate
	})
}

func copyPointsPointer(points *Points) *Points {
	if points == nil {
		return nil
	}
	copied := copyPoints(*points)
	return &copied
}

func copyPolygons(polygons []*Polygon) []*Polygon {
	return copySlice(polygons, func(polygon *Polygon) *Polygon {
		if polygon == nil {
			return nil
		}
		return &Polygon{Points: copyPointsPointer(polygon.Points)}
	})
}

func copyPolyLines(lines []*PolyLine) []*PolyLine {
	return copySlice(lines, func(line *PolyLine) *PolyLine {
		if line == nil {
			return nil
		}
		return &PolyLine{Points: copyPointsPointer(line.Points)}
	})
}

func copyTemplate(template *Template) *Template {
	return copyPointer(template, func(value *Template) *Template {
		return &Template{
			Tileset: copyTileset(value.Tileset),
			Object:  copyObject(value.Object),
		}
	})
}

func copyObject(object *Object) *Object {
	if object == nil {
		return nil
	}
	return &Object{
		ID:         object.ID,
		Name:       object.Name,
		Type:       object.Type,
		Class:      object.Class,
		X:          object.X,
		Y:          object.Y,
		Width:      object.Width,
		Height:     object.Height,
		Rotation:   object.Rotation,
		GID:        object.GID,
		Visible:    object.Visible,
		Properties: copyProperties(object.Properties),
		Ellipses: copySlice(object.Ellipses, func(ellipse *Ellipse) *Ellipse {
			if ellipse == nil {
				return nil
			}
			duplicate := *ellipse
			return &duplicate
		}),
		Polygons:       copyPolygons(object.Polygons),
		PolyLines:      copyPolyLines(object.PolyLines),
		Text:           copyText(object.Text),
		TemplateSource: object.TemplateSource,
		TemplateLoaded: object.TemplateLoaded,
		Template:       copyTemplate(object.Template),
	}
}

func copyObjectGroups(groups []*ObjectGroup) []*ObjectGroup {
	return copySlice(groups, func(group *ObjectGroup) *ObjectGroup {
		if group == nil {
			return nil
		}
		return &ObjectGroup{
			ID:         group.ID,
			Name:       group.Name,
			Class:      group.Class,
			Color:      copyHexColor(group.Color),
			Opacity:    group.Opacity,
			Visible:    group.Visible,
			OffsetX:    group.OffsetX,
			OffsetY:    group.OffsetY,
			DrawOrder:  group.DrawOrder,
			ParallaxX:  group.ParallaxX,
			ParallaxY:  group.ParallaxY,
			Properties: copyProperties(group.Properties),
			Objects:    copySlice(group.Objects, copyObject),
		}
	})
}

func copyImageLayers(layers []*ImageLayer) []*ImageLayer {
	return copySlice(layers, func(layer *ImageLayer) *ImageLayer {
		if layer == nil {
			return nil
		}
		return &ImageLayer{
			ID:         layer.ID,
			Name:       layer.Name,
			Class:      layer.Class,
			OffsetX:    layer.OffsetX,
			OffsetY:    layer.OffsetY,
			X:          layer.X,
			Y:          layer.Y,
			Opacity:    layer.Opacity,
			Visible:    layer.Visible,
			Properties: copyProperties(layer.Properties),
			Image:      copyImage(layer.Image),
			ParallaxX:  layer.ParallaxX,
			ParallaxY:  layer.ParallaxY,
			RepeatX:    layer.RepeatX,
			RepeatY:    layer.RepeatY,
		}
	})
}

func copyGroup(group *Group, m *Map, tilesetByOld map[*Tileset]*Tileset) *Group {
	if group == nil {
		return nil
	}
	duplicate := &Group{
		ID:           group.ID,
		Name:         group.Name,
		Class:        group.Class,
		OffsetX:      group.OffsetX,
		OffsetY:      group.OffsetY,
		Opacity:      group.Opacity,
		Visible:      group.Visible,
		ParallaxX:    group.ParallaxX,
		ParallaxY:    group.ParallaxY,
		Properties:   copyProperties(group.Properties),
		Layers:       make([]*Layer, len(group.Layers)),
		ObjectGroups: copyObjectGroups(group.ObjectGroups),
		ImageLayers:  copyImageLayers(group.ImageLayers),
		Groups:       make([]*Group, len(group.Groups)),
	}
	for i, layer := range group.Layers {
		duplicate.Layers[i] = copyLayer(layer, m, tilesetByOld)
	}
	for i, child := range group.Groups {
		duplicate.Groups[i] = copyGroup(child, m, tilesetByOld)
	}
	return duplicate
}
