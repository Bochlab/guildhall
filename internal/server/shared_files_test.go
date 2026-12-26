package server_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/catalog"
)

// A video is up to 30 MB, and a whole class plays it at once: every request answers from one copy in memory.
func TestManyPlayersShareOneCopyOfAVideo(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	files := basicsFiles()
	files["media/demo.mp4"] += strings.Repeat("frame", 6<<20/5) // over the 4 MB that a file might have been before
	a.writeCourse("basics", files)
	a.approveCourse(admin, a.submitFolder(admin, "basics"))
	c := catalog.New(a.pool, nil, nil)
	type player struct {
		who func(context.Context) (catalog.Viewer, error)
		id  int64
	}
	var class []player
	for i := range 5 {
		email := fmt.Sprintf("p%d@example.com", i)
		cookie := a.addPerson(email, false, false)
		a.assign(admin, map[string]any{"kind": "course", "slug": "basics", "personIds": []any{a.personID(admin, email)}})
		launch, _ := a.playAU(cookie, "basics", 0, "")
		v := catalog.Viewer{ID: int64(a.personID(admin, email).(float64)), Today: time.Now().Format(time.DateOnly)}
		class = append(class, player{func(context.Context) (catalog.Viewer, error) { return v, nil }, int64(launch.(float64))})
	}
	first := make([]*byte, 30)
	var wg sync.WaitGroup
	for i := range first {
		wg.Go(func() {
			p := class[i%len(class)]
			b, err := c.AUFile(t.Context(), p.who, p.id, "media/demo.mp4")
			if err != nil || len(b) != len(files["media/demo.mp4"]) {
				t.Errorf("player %d: %d bytes, %v", i, len(b), err)
				return
			}
			first[i] = &b[0]
		})
	}
	wg.Wait()
	for i, b := range first {
		if b == nil || b != first[0] {
			t.Fatalf("player %d has a copy of their own", i)
		}
	}
	// Sharing opens nothing: what is held for some is still refused to whoever has no launch of their own.
	stranger := func(context.Context) (catalog.Viewer, error) {
		return catalog.Viewer{ID: 0, Today: time.Now().Format(time.DateOnly)}, nil
	}
	if _, err := c.AUFile(t.Context(), stranger, class[0].id, "media/demo.mp4"); err == nil {
		t.Fatal("a stranger reads another's video")
	}
}
