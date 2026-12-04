package httpapi

import (
	"log"
	"net/http"
	"os"
	"strconv"
	"time"
)

func itoa(n int) string { return strconv.Itoa(n) }

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// readFileLimited reads an attachment for the readable viewer, capped at 1 MiB.
func readFileLimited(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 4096)
	var total int
	for {
		n, err := f.Read(tmp)
		buf = append(buf, tmp[:n]...)
		total += n
		if total > 1<<20 {
			buf = append(buf, []byte("\n... (truncated for viewer)")...)
			break
		}
		if err != nil {
			break
		}
	}
	return buf, nil
}

// logging is a minimal request logger using only the standard library.
func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s (%s)", r.Method, r.URL.Path, time.Since(start))
	})
}
