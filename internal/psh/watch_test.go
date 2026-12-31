package psh

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWatcherSampling(t *testing.T) {
	src := filepath.Join(t.TempDir(), "review.md")
	write := func(body string) string {
		t.Helper()
		if err := os.WriteFile(src, []byte("---\nname: review\ndescription: Review\n---\n"+body), 0600); err != nil {
			t.Fatal(err)
		}
		b, err := ReadBundle(src)
		if err != nil {
			t.Fatal(err)
		}
		return b.Digest
	}
	links := map[string]link{"review": {Source: src, Base: write("base")}}
	var w watcher
	start := time.Unix(1000, 0)
	check := func(seconds int, want bool, digest string) {
		t.Helper()
		stable, due := w.sample(links, start.Add(time.Duration(seconds)*time.Second))
		if due != want || stable["review"] != digest {
			t.Fatalf("at %ds: due=%v stable=%v", seconds, due, stable)
		}
	}
	check(0, true, "")
	write("draft")
	check(30, false, "")
	final := write("finished")
	check(60, false, "")
	check(90, true, final)
	check(120, false, final) // conflict or offline: don't keep fetching
	check(390, true, final)
	links["review"] = link{Source: src, Base: final} // acknowledged by notify
	check(420, false, "")
	check(690, true, "")
}
