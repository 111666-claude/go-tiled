/*
Copyright (c) 2026 Lauris Bukšis <lauris@nix.lv>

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
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// animationTestTileset returns an image based tileset holding tiles 0..5, where
// tile 1 loops over frames [0 (100ms), 3 (200ms)].
func animationTestTileset() *Tileset {
	return &Tileset{
		FirstGID:   1,
		TileWidth:  16,
		TileHeight: 16,
		TileCount:  6,
		Columns:    3,
		Image:      &Image{Source: "atlas.png", Width: 48, Height: 32},
		Tiles: []*TilesetTile{
			{ID: 1, Animation: []*AnimationFrame{
				{TileID: 0, Duration: 100},
				{TileID: 3, Duration: 200},
			}},
		},
	}
}

func TestTileset_AnimationDuration(t *testing.T) {
	ts := animationTestTileset()
	assert.Equal(t, 300*time.Millisecond, ts.AnimationDuration(1))
	assert.Zero(t, ts.AnimationDuration(0), "static tile has no animation")
	assert.Zero(t, ts.AnimationDuration(99), "unknown tile has no animation")
}

func TestTileset_GetAnimationTileID_Boundaries(t *testing.T) {
	ts := animationTestTileset()

	cases := []struct {
		name    string
		elapsed time.Duration
		want    uint32
	}{
		{"zero", 0, 0},
		{"inside first frame", 50 * time.Millisecond, 0},
		{"exactly on frame boundary", 100 * time.Millisecond, 3},
		{"inside second frame", 150 * time.Millisecond, 3},
		{"just before loop boundary", 299 * time.Millisecond, 3},
		{"exactly on loop boundary", 300 * time.Millisecond, 0},
		{"second loop, inside first frame", 350 * time.Millisecond, 0},
		{"second loop, inside second frame", 450 * time.Millisecond, 3},
		{"third loop start", 600 * time.Millisecond, 0},
		{"sub-millisecond time floors to zero", 999 * time.Microsecond, 0},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, ts.GetAnimationTileID(1, c.elapsed), c.name)
	}
}

// TestTileset_GetAnimationTileID_Example is the scenario from the task: two
// frames showing 100ms of red then 200ms of blue.
func TestTileset_GetAnimationTileID_Example(t *testing.T) {
	ts := &Tileset{
		TileWidth: 1, TileHeight: 1, TileCount: 3, Columns: 3,
		Image: &Image{Source: "atlas.png", Width: 3, Height: 1},
		Tiles: []*TilesetTile{{
			ID: 0,
			Animation: []*AnimationFrame{
				{TileID: 1, Duration: 100}, // red
				{TileID: 2, Duration: 200}, // blue
			},
		}},
	}

	assert.Equal(t, uint32(1), ts.GetAnimationTileID(0, 0), "0ms is red")
	assert.Equal(t, uint32(2), ts.GetAnimationTileID(0, 150*time.Millisecond), "150ms is blue")
	assert.Equal(t, uint32(1), ts.GetAnimationTileID(0, 300*time.Millisecond), "300ms is red again")
}

func TestTileset_GetAnimationTileID_StaticAndUnknown(t *testing.T) {
	ts := animationTestTileset()

	assert.Equal(t, uint32(0), ts.GetAnimationTileID(0, 150*time.Millisecond), "static tile is unchanged")
	assert.Equal(t, uint32(2), ts.GetAnimationTileID(2, 150*time.Millisecond), "tile without animation is unchanged")
	assert.Equal(t, uint32(99), ts.GetAnimationTileID(99, 150*time.Millisecond), "unknown tile is unchanged")

	var nilTileset Tileset
	assert.Equal(t, uint32(5), nilTileset.GetAnimationTileID(5, time.Second))
}

func TestTileset_GetAnimationTileID_NegativeTime(t *testing.T) {
	ts := animationTestTileset()
	assert.Equal(t, uint32(0), ts.GetAnimationTileID(1, -time.Second), "negative time is treated as zero, first frame")
	assert.Equal(t, uint32(0), ts.GetAnimationTileID(1, -200*time.Millisecond), "negative time is clamped to zero")
}

func TestTileset_GetAnimationTileID_HugeTime(t *testing.T) {
	ts := animationTestTileset()

	// 300ms period: any whole number of periods must land on the first frame,
	// and never overflow or hang.
	assert.Equal(t, uint32(0), ts.GetAnimationTileID(1, time.Duration(math.MaxInt64)))
	assert.Equal(t, uint32(0), ts.GetAnimationTileID(1, 300*time.Hour*24))

	// A time 100ms into a cycle, computed far beyond int64 nanoseconds if the
	// implementation used naive addition, must still select the second frame.
	elapsed := time.Duration(math.MaxInt64/int64(time.Millisecond)-100) * time.Millisecond
	want := ts.GetAnimationTileID(1, elapsed)
	// Reference: (MaxInt64 ms - 100) mod 300 == 200 mod 300 == 200 -> second frame.
	assert.Equal(t, uint32(3), want)
}

// TestTileset_GetAnimationTileID_ZeroDurationAndMissingFrames verifies that a
// zero-duration frame never stalls the timeline and a frame pointing at a tile
// which does not exist is skipped rather than selected (and later crashing the
// renderer). If every frame is unusable the original tile is returned.
func TestTileset_GetAnimationTileID_ZeroDurationAndMissingFrames(t *testing.T) {
	ts := &Tileset{
		TileWidth: 1, TileHeight: 1, TileCount: 4, Columns: 4,
		Image: &Image{Source: "atlas.png", Width: 4, Height: 1},
		Tiles: []*TilesetTile{
			{ID: 0, Animation: []*AnimationFrame{
				{TileID: 1, Duration: 0},   // never visible
				{TileID: 2, Duration: 100}, // shown for 0..99ms
				{TileID: 99, Duration: 50}, // missing tile: skipped
				{TileID: 1, Duration: 100}, // shown for 100..199ms
			}},
			{ID: 3, Animation: []*AnimationFrame{
				{TileID: 0, Duration: 0},
				{TileID: 99, Duration: 100},
			}},
		},
	}

	assert.Equal(t, 200*time.Millisecond, ts.AnimationDuration(0))
	assert.Equal(t, uint32(2), ts.GetAnimationTileID(0, 0))
	assert.Equal(t, uint32(2), ts.GetAnimationTileID(0, 99*time.Millisecond))
	assert.Equal(t, uint32(1), ts.GetAnimationTileID(0, 100*time.Millisecond))
	assert.Equal(t, uint32(2), ts.GetAnimationTileID(0, 200*time.Millisecond), "loops back to first usable frame")

	assert.Zero(t, ts.AnimationDuration(3), "all frames unusable")
	assert.Equal(t, uint32(3), ts.GetAnimationTileID(3, 123*time.Millisecond), "unusable animation falls back to the tile itself")
}

// TestTileset_GetAnimationTileID_ImageCollection verifies frame validation for
// image collection tilesets, where only explicitly listed tiles with an image
// exist.
func TestTileset_GetAnimationTileID_ImageCollection(t *testing.T) {
	ts := &Tileset{
		Tiles: []*TilesetTile{
			{ID: 10, Image: &Image{Source: "a.png"}},
			{ID: 11, Image: &Image{Source: "b.png"}},
			{ID: 12, Animation: []*AnimationFrame{
				{TileID: 10, Duration: 100},
				{TileID: 11, Duration: 100},
			}},
		},
	}

	assert.Equal(t, 200*time.Millisecond, ts.AnimationDuration(12))
	assert.Equal(t, uint32(10), ts.GetAnimationTileID(12, 0))
	assert.Equal(t, uint32(11), ts.GetAnimationTileID(12, 100*time.Millisecond))

	// A frame pointing at a tile without its own image is not usable.
	ts.Tiles[1].Image = nil
	assert.Equal(t, 100*time.Millisecond, ts.AnimationDuration(12))
	assert.Equal(t, uint32(10), ts.GetAnimationTileID(12, 150*time.Millisecond))
}
