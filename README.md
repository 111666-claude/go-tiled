# go-tiled

[![PkgGoDev](https://pkg.go.dev/badge/github.com/lafriks/go-tiled)](https://pkg.go.dev/github.com/lafriks/go-tiled)
[![Build Status](https://cloud.drone.io/api/badges/lafriks/go-tiled/status.svg?ref=refs/heads/master)](https://cloud.drone.io/lafriks/go-tiled)

Go library to parse Tiled map editor file format (TMX) and render map to image. Currently supports only orthogonal finite maps rendering out-of-the-box.

## Installing

```sh
go get github.com/lafriks/go-tiled
```

You can use `go get -u` to update the package. You can also just import and start using the package directly if you're using Go modules, and Go will then download the package on first compilation.

## Basic Usage

```go
package main

import (
    "fmt"
    "os"

    "github.com/lafriks/go-tiled"
    "github.com/lafriks/go-tiled/render"
)

const mapPath = "maps/map.tmx" // Path to your Tiled Map.

func main() {
    // Parse .tmx file.
    gameMap, err := tiled.LoadFile(mapPath)
    if err != nil {
        fmt.Printf("error parsing map: %s", err.Error())
        os.Exit(2)
    }

    fmt.Println(gameMap)

    // You can also render the map to an in-memory image for direct
    // use with the default Renderer, or by making your own.
    renderer, err := render.NewRenderer(gameMap)
    if err != nil {
        fmt.Printf("map unsupported for rendering: %s", err.Error())
        os.Exit(2)
    }

    // Render just layer 0 to the Renderer.
    err = renderer.RenderLayer(0)
    if err != nil {
        fmt.Printf("layer unsupported for rendering: %s", err.Error())
        os.Exit(2)
    }

    // Get a reference to the Renderer's output, an image.NRGBA struct.
    img := renderer.Result

    // Clear the render result after copying the output if separation of
    // layers is desired.
    renderer.Clear()

    // And so on. You can also export the image to a file by using the
    // Renderer's Save functions.
}
```
### Embedded Filesystems
To work with embedded file systems via the [embed package](https://pkg.go.dev/embed#FS), both the tilemap and renderer need to be initialized WithFileSystem.
```go
tm, err := tiled.LoadFile(mapPath, tiled.WithFileSystem(assets.Files))
...
r, err := render.NewRendererWithFileSystem(tm, assets.Files)

```

### Checking Wang seams

`Map.CheckWangSeams` verifies that adjacent tiles agree on their Wang edge
colors and that the corners meeting at each shared vertex agree as well. It
accounts for the horizontal, vertical and diagonal flip flags stored in the
layer's global tile IDs and never modifies the map or the Wang set.

```go
report, err := gameMap.CheckWangSeams(gameMap.Layers[0], gameMap.Tilesets[0].WangSets[0])
if err != nil {
    log.Fatal(err)
}

for _, conflict := range report.Conflicts {
    fmt.Println(conflict) // stable cell coordinates, direction and both colors
}
```

Empty cells, undefined colors, map borders, tiles from another tileset and
malformed Wang IDs never produce a conflict; they are reported through
`report.Issues` and summarized in `report.Stats`, so the check can be run
repeatedly in CI.

## Documentation

For further documentation, see <https://pkg.go.dev/github.com/lafriks/go-tiled> or run:

```sh
godoc github.com/lafriks/go-tiled
```
