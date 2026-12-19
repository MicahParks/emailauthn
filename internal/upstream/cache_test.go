package upstream

import (
	"strconv"
	"testing"
	"time"
)

func TestCacheBounds(t *testing.T) {
	start := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	tests := map[string]struct {
		puts       int
		size       int
		wantAtMost int
	}{
		"entries": {puts: 3 * maxCacheEntries, size: 1, wantAtMost: maxCacheEntries},
		"bytes":   {puts: 64, size: 1 << 20, wantAtMost: maxCacheBytes / (1 << 20)},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			var c cache[int]
			for i := range tc.puts {
				c.put(strconv.Itoa(i), i, tc.size, start.Add(time.Duration(i)*time.Second))
			}
			if len(c.entries) > tc.wantAtMost || c.bytes > maxCacheBytes {
				t.Fatalf("the cache holds %d entries of %d bytes, want at most %d entries and %d bytes", len(c.entries), c.bytes, tc.wantAtMost, maxCacheBytes)
			}
			total := 0
			for _, e := range c.entries {
				total += e.size
			}
			if total != c.bytes {
				t.Fatalf("the cache counts %d bytes, its entries hold %d", c.bytes, total)
			}
			newest := strconv.Itoa(tc.puts - 1)
			if e, ok := c.get(newest); !ok || e.value != tc.puts-1 {
				t.Fatal("the newest entry was evicted")
			}
			if _, ok := c.get("0"); ok {
				t.Fatal("the oldest entry outlived the bound")
			}
		})
	}
}

func TestCacheSkipsOversizedEntries(t *testing.T) {
	var c cache[string]
	c.put("kept", "v", 1, time.Now())
	c.put("huge", "v", maxCacheBytes+1, time.Now())
	if _, ok := c.get("huge"); ok {
		t.Fatal("an entry larger than the whole cache was kept")
	}
	if _, ok := c.get("kept"); !ok {
		t.Fatal("an oversized entry evicted the others")
	}
	c.put("kept", "w", 10, time.Now())
	if e, _ := c.get("kept"); e.value != "w" || c.bytes != e.size || len(c.entries) != 1 {
		t.Fatalf("replacing an entry left %d entries of %d bytes", len(c.entries), c.bytes)
	}
}
