// Examples
package tiled_test

import (
	"fmt"
	"os"

	"github.com/lafriks/go-tiled"
)

func ExampleTileset_GetTilesetTile() {
	var tiledMap *tiled.Map
	var err error
	tiledMap, err = tiled.LoadFile("assets/test_wangsets_w_properties_map.tmx")
	if err != nil {
		fmt.Printf("error parsing tiledMap: %s", err.Error())
		os.Exit(2)
	}

	// get the tile so that we can read its data
	tile, err := tiledMap.Layers[0].Tiles[0].Tileset.GetTilesetTile(15)
	if err != nil {
		panic(err)
	}

	fmt.Print(tile.ID)

	// Output:
	// 15
}

func ExampleWangSet_GetWangColors() {
	var tiledMap *tiled.Map
	var err error
	tiledMap, err = tiled.LoadFile("assets/test_wangsets_map.tmx")
	if err != nil {
		fmt.Printf("error parsing tiledMap: %s", err.Error())
		os.Exit(2)
	}

	fmt.Println(tiledMap.Tilesets[0].WangSets[0].Name)

	wangColors, err := tiledMap.Tilesets[0].WangSets[0].GetWangColors(16)
	if err != nil {
		panic(err)
	}

	fmt.Printf("  TopRight:    %s\n", wangColors[tiled.TopRight].Name)
	fmt.Printf("  BottomRight: %s\n", wangColors[tiled.BottomRight].Name)
	fmt.Printf("  BottomLeft:  %s\n", wangColors[tiled.BottomLeft].Name)
	fmt.Printf("  TopLeft:     %s\n", wangColors[tiled.TopLeft].Name)

	// Output:
	// Summer
	//   TopRight:    Rock
	//   BottomRight: Water
	//   BottomLeft:  Water
	//   TopLeft:     Rock
}

func ExampleMap_CheckWangSeams() {
	mapPath := "assets/wang_seams.tmx"

	tiledMap, err := tiled.LoadFile(mapPath)
	if err != nil {
		fmt.Printf("error parsing map: %s", err.Error())
		os.Exit(2)
	}

	// Pick the Wang set defined by the tileset used on the layer.
	wangSet := tiledMap.Tilesets[0].WangSets[0]

	report, err := tiledMap.CheckWangSeams(tiledMap.Layers[0], wangSet)
	if err != nil {
		fmt.Printf("error checking seams: %s", err.Error())
		os.Exit(2)
	}

	fmt.Printf("%d seams checked, %d conflicts, %d skipped cells\n",
		report.Stats.EdgeSeamsChecked, len(report.Conflicts), report.Stats.UnusableCells)

	for _, conflict := range report.Conflicts {
		fmt.Println(conflict)
	}

	// Output:
	// 8 seams checked, 3 conflicts, 0 skipped cells
	// edge right: (1,0) right color 1 vs (2,0) left color 2
	// edge right: (2,0) right color 3 vs (3,0) left color 1
	// edge right: (0,1) right color 2 vs (1,1) left color 1
}
