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

package render

import "container/list"

const (
	// DefaultTileCacheSize is the default maximum number of cropped tile
	// images kept by a Renderer. A tile image is only cropped when a layer or
	// a tile object actually uses it, so a map that draws a handful of tiles
	// from a large atlas only ever caches those tiles instead of every tile
	// in the atlas. When the limit is reached the least recently used tile
	// images are dropped; drawing them again re-crops identical pixels.
	DefaultTileCacheSize = 4096

	// DefaultSourceCacheSize is the default maximum number of decoded
	// tileset source (atlas) images kept by a Renderer. Cropped tile images
	// are independent copies, so evicting a source never invalidates cached
	// tiles. It only means that a later crop from that atlas has to decode
	// the source file again.
	DefaultSourceCacheSize = 16
)

// cacheIndex tracks the least-recently-used order of the keys stored in one
// of a Renderer's image maps. The images themselves stay in plain maps so
// their contents and sizes remain ordinary, directly inspectable data; this
// type only holds the recency bookkeeping.
//
// A negative limit disables eviction and a limit of zero keeps the cache
// permanently empty.
type cacheIndex[K comparable] struct {
	order *list.List
	elems map[K]*list.Element
	limit int
}

func newCacheIndex[K comparable](limit int) *cacheIndex[K] {
	return &cacheIndex[K]{
		order: list.New(),
		elems: make(map[K]*list.Element),
		limit: limit,
	}
}

// record marks key as the most recently used entry, inserting it if needed,
// and returns the keys that must be evicted to respect the limit. Callers
// remove those keys from the image map this index describes.
func (c *cacheIndex[K]) record(key K) (evicted []K) {
	if c.order == nil {
		c.order = list.New()
	}
	if c.elems == nil {
		c.elems = make(map[K]*list.Element)
	}

	if el, ok := c.elems[key]; ok {
		c.order.MoveToFront(el)
	} else {
		c.elems[key] = c.order.PushFront(key)
	}

	return c.trim()
}

// setLimit changes the limit while preserving the existing recency order,
// evicting the least recently used entries that no longer fit.
func (c *cacheIndex[K]) setLimit(limit int) (evicted []K) {
	c.limit = limit
	return c.trim()
}

// trim evicts least recently used entries until the cache fits the limit.
func (c *cacheIndex[K]) trim() (evicted []K) {
	if c.limit < 0 {
		return nil
	}
	for len(c.elems) > c.limit {
		oldest := c.order.Back()
		if oldest == nil {
			break
		}
		c.order.Remove(oldest)
		key, ok := oldest.Value.(K)
		if !ok {
			continue
		}
		delete(c.elems, key)
		evicted = append(evicted, key)
	}
	return evicted
}
