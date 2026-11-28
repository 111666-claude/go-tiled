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

### Map Validation
A map can be decoded successfully while still referencing resources that do
not exist or tile IDs that are out of range. `Map.Validate` performs a
read-only semantic check of an already loaded map and returns every
independently discoverable problem as a stable, ordered list of diagnostics;
it never modifies the map or loads additional resources.

```go
gameMap, err := tiled.LoadFile(mapPath)
if err != nil {
    // syntax / decoding error
    os.Exit(2)
}

if diags := gameMap.Validate(); len(diags) > 0 {
    for _, d := range diags {
        // d.Kind identifies the error type, e.g. tiled.DiagnosticTileOutOfRange
        // Layer, object and tileset location fields are populated as relevant.
        fmt.Printf("%s: %s\n", d.Kind, d.Message)
    }
}
```

The empty GID `0`, legal Tiled flip bits and sparse tile IDs (local IDs
without an explicit `<tile>` element but inside the tileset) are treated as
valid, and tilesets or templates that are not referenced by the map are not
reported.

## Documentation

For further documentation, see <https://pkg.go.dev/github.com/lafriks/go-tiled> or run:

```sh
godoc github.com/lafriks/go-tiled
```
