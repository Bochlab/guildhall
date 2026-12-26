package catalog

import (
	"context"
	"errors"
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
		v, err := l.load(t.Context(), k, func() (*int, int, error) {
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
	if _, err := l.load(t.Context(), "bad", func() (*int, int, error) { return nil, 0, fmt.Errorf("no") }); err == nil || len(l.held) != 1 {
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

// One slow read, such as a large video's, holds up only those who want the same, and they may leave.
func TestASlowReadHoldsUpNobodyElse(t *testing.T) {
	t.Parallel()
	l := lru[string, int]{most: 10}
	started, finish := make(chan struct{}), make(chan struct{})
	go l.load(context.Background(), "video", func() (int, int, error) { close(started); <-finish; return 1, 1, nil })
	<-started
	other := make(chan int)
	go func() {
		v, _ := l.load(context.Background(), "picture", func() (int, int, error) { return 2, 1, nil })
		other <- v
	}()
	select {
	case v := <-other:
		if v != 2 {
			t.Fatalf("the picture is %d", v)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a picture waits for a video")
	}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := l.load(gone, "video", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("who left: %v", err)
	}
	close(finish)
	if v, err := l.load(context.Background(), "video", func() (int, int, error) { return 3, 1, nil }); v != 1 || err != nil {
		t.Fatalf("the video is %d, %v", v, err)
	}
}
