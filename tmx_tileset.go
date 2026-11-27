package tiled

import (
	"errors"
	"image"
	"math"
	"path/filepath"
	"time"
)

// Tileset is collection of tiles
type Tileset struct {
	// Base directory
	baseDir string

	// The TMX format version, generally 1.0.
	Version string `xml:"version,attr"`
	// The Tiled version used to generate this file
	TiledVersion string `xml:"tiledversion,attr"`
	// The first global tile ID of this tileset (this global ID maps to the first tile in this tileset).
	FirstGID uint32 `xml:"firstgid,attr"`
	// If this tileset is stored in an external TSX (Tile Set XML) file, this attribute refers to that file.
	// That TSX file has the same structure as the <tileset> element described here. (There is the firstgid
	// attribute missing and this source attribute is also not there. These two attributes are kept in the
	// TMX map, since they are map specific.)
	Source string `xml:"source,attr"`
	// External TSX source loaded.
	SourceLoaded bool `xml:"-"`
	// The name of this tileset.
	Name string `xml:"name,attr"`
	// The class of this tileset (since 1.9, defaults to "").
	Class string `xml:"class,attr"`
	// The (maximum) width of the tiles in this tileset.
	TileWidth int `xml:"tilewidth,attr"`
	// The (maximum) height of the tiles in this tileset.
	TileHeight int `xml:"tileheight,attr"`
	// The spacing in pixels between the tiles in this tileset (applies to the tileset image).
	Spacing int `xml:"spacing,attr"`
	// The margin around the tiles in this tileset (applies to the tileset image).
	Margin int `xml:"margin,attr"`
	// The number of tiles in this tileset (since 0.13)
	TileCount int `xml:"tilecount,attr"`
	// The number of tile columns in the tileset. For image collection tilesets it is editable and is used when displaying the tileset. (since 0.15)
	Columns int `xml:"columns,attr"`
	// Offset in pixels, to be applied when drawing a tile from the related tileset. When not present, no offset is applied.
	TileOffset *TilesetTileOffset `xml:"tileoffset"`
	// Custom properties
	Properties Properties `xml:"properties>property"`
	// Embedded image
	Image *Image `xml:"image"`
	// Defines an array of terrain types, which can be referenced from the terrain of the tile element.
	TerrainTypes []*Terrain `xml:"terraintypes>terrain"`
	// Tiles in tileset
	Tiles []*TilesetTile `xml:"tile"`
	// Contains the list of Wang sets defined for this tileset.
	WangSets WangSets `xml:"wangsets>wangset"`
}

// BaseDir returns the base directory.
func (ts *Tileset) BaseDir() string {
	return ts.baseDir
}

// SetBaseDir sets the base directory.
func (ts *Tileset) SetBaseDir(baseDir string) {
	ts.baseDir = baseDir
}

// GetFileFullPath returns path to file relative to tileset file
func (ts *Tileset) GetFileFullPath(fileName string) string {
	return filepath.Join(ts.baseDir, fileName)
}

// TilesetTileOffset is used to specify an offset in pixels, to be applied when drawing a tile from the related tileset. When not present, no offset is applied
type TilesetTileOffset struct {
	// Horizontal offset in pixels
	X int `xml:"x,attr"`
	// Vertical offset in pixels (positive is down)
	Y int `xml:"y,attr"`
}

// Terrain type
type Terrain struct {
	// The name of the terrain type.
	Name string `xml:"name,attr"`
	// The local tile-id of the tile that represents the terrain visually.
	Tile uint32 `xml:"tile,attr"`
	// Custom properties
	Properties Properties `xml:"properties>property"`
}

// TilesetTile information
type TilesetTile struct {
	// The local tile ID within its tileset.
	ID uint32 `xml:"id,attr"`
	// The type of the tile. Refers to an object type and is used by tile objects. (optional) (since 1.0, until 1.8)
	//
	// Deprecated: replaced by Class since 1.9
	Type string `xml:"type,attr"`
	// The type of the tile. Refers to an object type and is used by tile objects. (optional) (renamed from 'type' since 1.9)
	Class string `xml:"class,attr"`
	// X is position of the sub-rectangle representing this tile (default: 0)
	X int `xml:"x,attr"`
	// Y is position of the sub-rectangle representing this tile (default: 0)
	Y int `xml:"y,attr"`
	// Width of the sub-rectangle representing this tile (defaults to the image width)
	Width int `xml:"width,attr"`
	// Height of the sub-rectangle representing this tile (defaults to the image height)
	Height int `xml:"height,attr"`
	// Defines the terrain type of each corner of the tile, given as comma-separated indexes in the terrain types
	// array in the order top-left, top-right, bottom-left, bottom-right.
	// Leaving out a value means that corner has no terrain. (optional) (since 0.9)
	Terrain string `xml:"terrain,attr"`
	// A percentage indicating the probability that this tile is chosen when it competes with others while editing with the terrain tool. (optional) (since 0.9)
	Probability float32 `xml:"probability,attr"`
	// Custom properties
	Properties Properties `xml:"properties>property"`
	// Embedded image
	Image *Image `xml:"image"`
	// Tile object groups
	ObjectGroups []*ObjectGroup `xml:"objectgroup"`
	// List of animation frames
	Animation []*AnimationFrame `xml:"animation>frame"`
}

// AnimationFrame is single frame of animation
type AnimationFrame struct {
	// The local ID of a tile within the parent tileset.
	TileID uint32 `xml:"tileid,attr"`
	// How long (in milliseconds) this frame should be displayed before advancing to the next frame.
	Duration uint32 `xml:"duration,attr"`
}

// AnimationDuration returns the total length of the animation loop of the tile
// with the given local ID. It is the sum of the durations of the frames that
// can actually be displayed: frames with a zero duration and frames that
// reference a tile which does not exist in this tileset are ignored, since they
// either never contribute any visible time or cannot be rendered. The returned
// duration is zero for static tiles, tiles without animation, and animations
// that consist solely of such unusable frames.
func (ts *Tileset) AnimationDuration(tileID uint32) time.Duration {
	tile, err := ts.GetTilesetTile(tileID)
	if err != nil {
		return 0
	}

	var total uint64
	for _, frame := range tile.Animation {
		if !ts.isUsableAnimationFrame(frame) {
			continue
		}
		total += uint64(frame.Duration)
	}

	// Durations are stored in milliseconds; saturate rather than wrapping if a
	// pathological animation would exceed the range of time.Duration.
	if total > uint64(math.MaxInt64/int64(time.Millisecond)) {
		return time.Duration(math.MaxInt64)
	}
	return time.Duration(total) * time.Millisecond
}

// GetAnimationTileID returns the local tile ID that should be displayed for
// tileID after elapsed time of playback. Animations loop forever, so the
// elapsed time is taken modulo the total animation length; a time that is
// exactly on a frame boundary shows the frame that starts at that moment, and
// a time that is exactly on the loop boundary wraps around to the first frame.
//
// Static tiles, tiles without animation, unknown tile IDs and animations made
// up solely of unusable frames (zero duration, or a frame pointing at a tile
// that does not exist in this tileset) return tileID unchanged, so callers can
// always render the result.
//
// Elapsed time is measured in whole milliseconds, matching Tiled's frame
// durations; something shorter than a millisecond is treated as zero. A
// negative elapsed time is treated as zero. Only frames of the tile itself are
// considered; an animation frame that references another animated tile is
// drawn as that tile's own image rather than being expanded recursively.
func (ts *Tileset) GetAnimationTileID(tileID uint32, elapsed time.Duration) uint32 {
	tile, err := ts.GetTilesetTile(tileID)
	if err != nil || tile == nil || len(tile.Animation) == 0 {
		return tileID
	}

	// Frames that can never be displayed are dropped from the timeline entirely
	// so that they cannot stall playback or select an image outside the tileset.
	var total uint64
	for _, frame := range tile.Animation {
		if ts.isUsableAnimationFrame(frame) {
			total += uint64(frame.Duration)
		}
	}
	if total == 0 {
		return tileID
	}

	if elapsed < 0 {
		elapsed = 0
	}

	// Work in whole milliseconds as an unsigned value. time.Duration is an
	// int64 nanosecond count, so this also makes the modulo immune to overflow
	// for very large elapsed times.
	elapsedMs := uint64(elapsed/time.Millisecond) % total

	var cumulative uint64
	var last uint32
	for _, frame := range tile.Animation {
		if !ts.isUsableAnimationFrame(frame) {
			continue
		}
		last = frame.TileID
		duration := uint64(frame.Duration)
		if elapsedMs < cumulative+duration {
			return frame.TileID
		}
		cumulative += duration
	}

	// Unreachable after the modulo above; the last usable frame is a safe
	// fallback.
	return last
}

// isUsableAnimationFrame reports whether frame can be part of a tile's
// animation timeline. A frame needs a positive duration to be visible for any
// amount of time, and must reference a tile that exists in this tileset so that
// rendering it can never go out of bounds.
func (ts *Tileset) isUsableAnimationFrame(frame *AnimationFrame) bool {
	if frame == nil || frame.Duration == 0 {
		return false
	}
	return ts.hasTile(frame.TileID)
}

// hasTile reports whether tileID refers to a tile present in this tileset. For
// image collection tilesets (no single tileset image) only the explicitly
// defined tiles that have an image exist; for image based tilesets every ID in
// [0, tileCount) exists, where tileCount falls back to the number of tiles that
// fit in the image when the tileset does not declare one.
func (ts *Tileset) hasTile(tileID uint32) bool {
	if ts.Image == nil {
		for _, tile := range ts.Tiles {
			if tile != nil && tile.ID == tileID && tile.Image != nil {
				return true
			}
		}
		return false
	}

	count := ts.TileCount
	if count <= 0 {
		count = ts.tileCountFromImage()
	}
	return tileID < uint32(count)
}

// tileCountFromImage derives the number of tiles in an image based tileset from
// its atlas image geometry. It mirrors GetTileRect's column calculation and
// returns zero when the geometry is not usable, which makes every frame ID
// invalid and keeps playback on the tile's own static image.
func (ts *Tileset) tileCountFromImage() int {
	img, tw, th := ts.Image, ts.TileWidth, ts.TileHeight
	if img == nil || tw <= 0 || th <= 0 {
		return 0
	}

	columns := ts.Columns
	if columns <= 0 {
		columns = img.Width / (tw + ts.Spacing)
	}
	rows := img.Height / (th + ts.Spacing)
	if columns <= 0 || rows <= 0 {
		return 0
	}
	return columns * rows
}

// GetTileRect returns a rectangle that contains the tile in the tileset.Image
func (ts *Tileset) GetTileRect(tileID uint32) image.Rectangle {
	tilesetColumns := ts.Columns

	if tilesetColumns == 0 {
		tilesetColumns = ts.Image.Width / (ts.TileWidth + ts.Spacing)
	}

	x := int(tileID) % tilesetColumns
	y := int(tileID) / tilesetColumns

	xOffset := int(x)*ts.Spacing + ts.Margin
	yOffset := int(y)*ts.Spacing + ts.Margin

	return image.Rect(x*ts.TileWidth+xOffset,
		y*ts.TileHeight+yOffset,
		(x+1)*ts.TileWidth+xOffset,
		(y+1)*ts.TileHeight+yOffset)
}

// GetTilesetTile returns TilesetTile by tileID
func (ts *Tileset) GetTilesetTile(tileID uint32) (*TilesetTile, error) {
	var tile *TilesetTile
	for _, t := range ts.Tiles {
		if t != nil && t.ID == tileID {
			tile = t
			break
		}
	}

	if tile == nil {
		return nil, errors.New("no tilesetTile matches the given Id")
	}

	return tile, nil
}
