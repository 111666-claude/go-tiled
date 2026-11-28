// Package render can be used to render parsed map to image.
// Currently supports only orthogonal rendering out-of-the-box.
//
// Tile images are cropped from their tileset atlas (or decoded from their
// image collection entry) the first time a layer or tile object draws them,
// and the result is reused for later draws. A map that only draws a few tiles
// from a large atlas therefore only caches those tiles. Both the cropped tile
// images and the decoded tileset source images are kept in least-recently-used
// bounded caches (see DefaultTileCacheSize and DefaultSourceCacheSize); use
// SetTileCacheSize, SetSourceCacheSize and the Clear*Cache methods to tune or
// drop them. Rendering is unchanged by cache size or clearing: evicted tiles
// are re-cropped with identical pixels.
package render
