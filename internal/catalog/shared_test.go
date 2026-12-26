package catalog

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// Whoever asks at the same time shares one read, what was used last stays, and the newest stays whatever its size.
func TestWhatIsReadLastIsSharedAndBounded(t *testing.T) {
	t.Parallel()
	l := lru[string, *int]{most: 10}
	var reads atomic.Int32
	load := func(k string, size int) *int {
		v, err := l.load(k, func() (*int, int, error) {
			reads.Add(1)
			time.Sleep(10 * time.Millisecond)
			return new(int), size, nil
		})
		if err != nil {
			t.Error(err)
		}
		return v
	}
	got := make([]*int, 30)
	var wg sync.WaitGroup
	for i := range got {
		wg.Go(func() { got[i] = load("a", 4) })
	}
	wg.Wait()
	for _, v := range got {
		if v != got[0] {
			t.Fatal("two copies of one thing")
		}
	}
	if n := reads.Load(); n != 1 {
		t.Fatalf("read %d times for 30 who asked at once", n)
	}
	load("b", 4)
	load("a", 4)
	load("c", 4) // over 10: b was used longest ago
	for k, want := range map[string]bool{"a": true, "b": false, "c": true} {
		if _, ok := l.get(k); ok != want {
			t.Errorf("%s is held: %v", k, ok)
		}
	}
	load("big", 50)
	if _, ok := l.get("big"); !ok || len(l.held) != 1 {
		t.Errorf("after one larger than the bound: %d held, it is there: %v", len(l.held), ok)
	}
	if _, err := l.load("bad", func() (*int, int, error) { return nil, 0, fmt.Errorf("no") }); err == nil || len(l.held) != 1 {
		t.Errorf("a read that failed is kept: %v", err)
	}
}

// A server that was busy gives the memory back once nobody reads.
func TestWhatNobodyReadsIsLetGo(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		l := lru[string, int]{most: 10}
		l.put("a", 1, 4)
		for range 2 {
			time.Sleep(unused - time.Minute)
			if _, ok := l.get("a"); !ok {
				t.Fatal("gone although someone read it meanwhile")
			}
		}
		time.Sleep(unused + time.Minute)
		if _, ok := l.get("a"); ok {
			t.Fatal("still held")
		}
	})
}

// Previews hold their packages in memory: the oldest end when a new one takes them over the bound.
func TestPreviewsTakeABoundedPartOfTheMemory(t *testing.T) {
	t.Parallel()
	now := time.Now()
	p := (&Catalog{}).NewPreviews(time.Now)
	add := func(id string, mb int) {
		now = now.Add(time.Minute)
		p.addLocked(&preview{id: id, created: now, pkg: Package{Zip: make([]byte, mb<<20)}, end: func() {}})
	}
	held := func() (out string) {
		for _, id := range []string{"one", "two", "three", "four"} {
			if p.m[id] != nil {
				out += id + " "
			}
		}
		return out
	}
	add("one", 60)
	add("two", 60)
	if h := held(); h != "one two " {
		t.Fatalf("two of 60 MB fit: %s", h)
	}
	add("three", 60)
	if h := held(); h != "two three " {
		t.Fatalf("a third of 60 MB ends the oldest alone: %s", h)
	}
	add("four", 200)
	if h := held(); h != "four " {
		t.Fatalf("one larger than the bound plays alone: %s", h)
	}
}
