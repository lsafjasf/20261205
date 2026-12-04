package archive_test

import (
	"path/filepath"
	"sync"
	"testing"

	"multimodalchat/internal/archive"
)

type row struct {
	N int `json:"n"`
}

func TestConcurrentAppendKeepsEveryRecord(t *testing.T) {
	file, err := archive.Open[row](t.TempDir(), "rows.json")
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for i := 1; i <= 30; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			if err := file.Append(row{N: n}); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()

	rows, err := file.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 30 {
		t.Fatalf("expected 30 rows after concurrent appends, got %d (%s)", len(rows), filepath.Base(file.Path()))
	}
}
