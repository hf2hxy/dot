// SPDX-License-Identifier: Unlicense OR MIT

package gpu

import "testing"

// A path that comes back into view must stay cached while it is drawn,
// even if a freed slot still remembers its key.
func TestOpCacheReturningKey(t *testing.T) {
	key := func(i int) opKey { return opKey{strokeWidth: float32(i)} }
	c := newOpCache()
	use := func(keys ...int) (built int) {
		for _, k := range keys {
			if _, ok := c.get(key(k)); !ok {
				c.put(key(k), opCacheValue{})
				built++
			}
		}
		c.frame()
		return built
	}
	use(1, 2, 3)
	use(4)    // the rest leave
	use(1, 4) // one comes back, in another slot than it had
	for i := range 3 {
		if n := use(1, 4); n != 0 {
			t.Fatalf("frame %d rebuilt %d paths that were already there", i, n)
		}
	}
}
