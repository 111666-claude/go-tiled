// Tool to convert a TMX file to an image.
package main

import (
	"flag"
	"fmt"
	"image/color"
	"os"

	"github.com/lafriks/go-tiled"
	"github.com/lafriks/go-tiled/render"
)

func main() {
	outlines := flag.Bool("outlines", false, "draw outlines for shape objects (rectangles, polygons, polylines, ellipses)")
	outlineWidth := flag.Float64("outline-width", 1, "outline line width in pixels")
	outlineColor := flag.String("outline-color", "#ff0000ff", "outline color as #RRGGBB or #RRGGBBAA")
	flag.Parse()

	filename := flag.Arg(0)
	img := flag.Arg(1)
	if img == "" {
		img = "map.png"
	}

	m, err := tiled.LoadFile(filename)
	if err != nil {
		fmt.Println(err)
		return
	}

	rend, err := render.NewRenderer(m)
	if err != nil {
		fmt.Println(err)
		return
	}

	if err = rend.RenderVisibleLayers(); err != nil {
		fmt.Println(err)
		return
	}

	// Outlines are opt-in so the default output of this tool is unchanged.
	if *outlines {
		if err = rend.RenderVisibleObjectGroups(); err != nil {
			fmt.Println(err)
			return
		}

		outlineOptions := render.OutlineOptions{LineWidth: *outlineWidth}
		if *outlineColor != "" {
			c, err := tiled.ParseHexColor(*outlineColor)
			if err != nil {
				fmt.Println(err)
				return
			}
			outlineOptions.Color = colorColor(c)
		}

		if err = rend.RenderVisibleObjectGroupOutlines(outlineOptions); err != nil {
			fmt.Println(err)
			return
		}
	}

	w, err := os.Create(img)
	if err != nil {
		fmt.Println(err)
		return
	}
	defer w.Close()
	if err := rend.SaveAsPng(w); err != nil {
		fmt.Println(err)
		return
	}
}

// colorColor adapts a parsed HexColor to color.Color. The pointer receiver of
// HexColor's RGBA method means a value is not usable directly.
func colorColor(c tiled.HexColor) color.Color {
	return &c
}
