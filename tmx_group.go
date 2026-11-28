/*
Copyright (c) 2020 Lauris Bukšis-Haberkorns <lauris@nix.lv>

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
	"encoding/xml"
)

// Group is a group layer, used to organize the layers of the map in a hierarchy.
type Group struct {
	// Unique ID of the layer.
	// Each layer that added to a map gets a unique id. Even if a layer is deleted,
	// no layer ever gets the same ID. Can not be changed in Tiled. (since Tiled 1.2)
	ID uint32 `xml:"id,attr"`
	// The name of the group layer.
	Name string `xml:"name,attr"`
	// The class of the group layer (since 1.9, defaults to "").
	Class string `xml:"class,attr"`
	// Rendering offset of the image layer in pixels. Defaults to 0. (since 0.15)
	OffsetX int `xml:"offsetx,attr"`
	// Rendering offset of the image layer in pixels. Defaults to 0. (since 0.15)
	OffsetY int `xml:"offsety,attr"`
	// The opacity of the layer as a value from 0 to 1. Defaults to 1.
	Opacity float32 `xml:"opacity,attr"`
	// Whether the layer is shown (1) or hidden (0). Defaults to 1.
	Visible bool `xml:"visible,attr"`
	// The parallax x factor of the layer 0 - 1.0
	ParallaxX float32 `xml:"parallaxx,attr"`
	// The parallax y factor of the layer 0 - 1.0
	ParallaxY float32 `xml:"parallaxy,attr"`
	// Custom properties
	Properties Properties `xml:"properties>property"`
	// Map layers
	Layers []*Layer `xml:"layer"`
	// Map object groups
	ObjectGroups []*ObjectGroup `xml:"objectgroup"`
	// Image layers
	ImageLayers []*ImageLayer `xml:"imagelayer"`
	// Group layers
	Groups []*Group `xml:"group"`
	// All layers (tile layers, object groups, image layers and group layers) in
	// the exact order they appear in the TMX file. Exactly one field of each
	// entry is set.
	LayerEntries []*LayerEntry `xml:"-"`
}

// UnmarshalXML decodes a single XML element beginning with the given start element.
func (g *Group) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	item := aliasGroup{}
	item.SetDefaults()

	if err := decodeAttrs(&item, start); err != nil {
		return err
	}

	// Decode child elements one by one so that the original order of the
	// different layer kinds is preserved in LayerEntries.
loop:
	for {
		tok, err := d.Token()
		if err != nil {
			return err
		}

		switch se := tok.(type) {
		case xml.StartElement:
			switch se.Name.Local {
			case "layer":
				layer := &Layer{}
				if err := d.DecodeElement(layer, &se); err != nil {
					return err
				}
				item.Layers = append(item.Layers, layer)
				item.LayerEntries = append(item.LayerEntries, &LayerEntry{Layer: layer})
			case "objectgroup":
				objectGroup := &ObjectGroup{}
				if err := d.DecodeElement(objectGroup, &se); err != nil {
					return err
				}
				item.ObjectGroups = append(item.ObjectGroups, objectGroup)
				item.LayerEntries = append(item.LayerEntries, &LayerEntry{ObjectGroup: objectGroup})
			case "imagelayer":
				imageLayer := &ImageLayer{}
				if err := d.DecodeElement(imageLayer, &se); err != nil {
					return err
				}
				item.ImageLayers = append(item.ImageLayers, imageLayer)
				item.LayerEntries = append(item.LayerEntries, &LayerEntry{ImageLayer: imageLayer})
			case "group":
				group := &Group{}
				if err := d.DecodeElement(group, &se); err != nil {
					return err
				}
				item.Groups = append(item.Groups, group)
				item.LayerEntries = append(item.LayerEntries, &LayerEntry{Group: group})
			case "properties":
				var properties struct {
					Properties Properties `xml:"property"`
				}
				if err := d.DecodeElement(&properties, &se); err != nil {
					return err
				}
				item.Properties = properties.Properties
			default:
				if err := d.Skip(); err != nil {
					return err
				}
			}
		case xml.EndElement:
			if se.Name == start.Name {
				break loop
			}
		}
	}

	*g = (Group)(item)

	return nil
}

// DecodeGroup decodes Group data. This includes all subgroups and the Layer
// data for each.
func (g *Group) DecodeGroup(m *Map) error {
	for i := 0; i < len(g.Groups); i++ {
		g := g.Groups[i]
		if err := g.DecodeGroup(m); err != nil {
			return err
		}
	}

	for i := 0; i < len(g.Layers); i++ {
		l := g.Layers[i]
		if err := l.DecodeLayer(m); err != nil {
			return err
		}
	}

	for _, og := range g.ObjectGroups {
		if err := og.DecodeObjectGroup(m); err != nil {
			return err
		}
	}

	return nil
}
