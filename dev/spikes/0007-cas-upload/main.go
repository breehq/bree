// Spike 0007: what it costs to describe a working tree by content (path → sha256)
// so the CLI uploads only the blobs the server doesn't have. Hashes locally; the
// "server" is a file of known hashes, so no content is copied anywhere.
// Throwaway code; see docs/spikes/0007 in the home repo.
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

type entry struct {
	Path  string
	Mode  os.FileMode
	Size  int64
	Mtime int64
	Ino   uint64
	Hash  string
}

// files lists what git would: tracked plus untracked, minus ignored.
func files(dir string) []string {
	out, err := exec.Command("git", "-C", dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard").Output()
	if err != nil {
		log.Fatal(err)
	}
	var paths []string
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths
}

func main() {
	dir := flag.String("dir", ".", "working tree")
	cachePath := flag.String("cache", "", "stat cache file (like git's index)")
	storePath := flag.String("store", "", "file of hashes the server already has")
	flag.Parse()

	cache := map[string]entry{}
	var cacheWritten int64
	if f, err := os.Open(*cachePath); err == nil {
		gob.NewDecoder(f).Decode(&cache)
		if st, err := f.Stat(); err == nil {
			cacheWritten = st.ModTime().UnixNano()
		}
		f.Close()
	}

	t0 := time.Now()
	paths := files(*dir)
	tList := time.Since(t0)

	entries := make([]entry, len(paths))
	var hashedBytes, reused int64
	var mu sync.Mutex
	work := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < runtime.NumCPU(); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range work {
				p := paths[i]
				full := filepath.Join(*dir, p)
				st, err := os.Lstat(full)
				if err != nil {
					continue
				}
				sys := st.Sys().(*syscall.Stat_t)
				e := entry{Path: p, Mode: st.Mode(), Size: st.Size(), Mtime: st.ModTime().UnixNano(), Ino: sys.Ino}
				// Reuse a cached hash only when the file is unchanged and wasn't modified
				// as the cache was written (git's "racy" rule).
				if c, ok := cache[p]; ok && c.Size == e.Size && c.Mtime == e.Mtime && c.Ino == e.Ino && c.Mtime < cacheWritten {
					e.Hash = c.Hash
					mu.Lock()
					reused++
					mu.Unlock()
				} else {
					h := sha256.New()
					if st.Mode()&os.ModeSymlink != 0 {
						target, _ := os.Readlink(full)
						h.Write([]byte(target))
					} else if st.Mode().IsRegular() {
						f, err := os.Open(full)
						if err != nil {
							continue
						}
						n, _ := io.Copy(h, f)
						f.Close()
						mu.Lock()
						hashedBytes += n
						mu.Unlock()
					}
					e.Hash = hex.EncodeToString(h.Sum(nil))
				}
				entries[i] = e
			}
		}()
	}
	for i := range paths {
		work <- i
	}
	close(work)
	wg.Wait()
	tHash := time.Since(t0) - tList

	sort.Slice(entries, func(a, b int) bool { return entries[a].Path < entries[b].Path })
	var manifest bytes.Buffer
	var total int64
	for _, e := range entries {
		if e.Hash == "" {
			continue
		}
		total += e.Size
		fmt.Fprintf(&manifest, "%o %s %d %s\n", e.Mode, e.Hash, e.Size, e.Path)
	}
	tree := sha256.Sum256(manifest.Bytes())
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	zw.Write(manifest.Bytes())
	zw.Close()

	// The server answers "which of these do you lack?"; we count what would upload.
	known := map[string]bool{}
	if b, err := os.ReadFile(*storePath); err == nil {
		for _, h := range strings.Fields(string(b)) {
			known[h] = true
		}
	}
	var missingBlobs, missingBytes int64
	seen := map[string]bool{}
	for _, e := range entries {
		if e.Hash == "" || known[e.Hash] || seen[e.Hash] {
			continue
		}
		seen[e.Hash] = true
		missingBlobs++
		missingBytes += e.Size
	}
	uniq := map[string]bool{}
	for _, e := range entries {
		uniq[e.Hash] = true
	}

	if *storePath != "" {
		f, _ := os.OpenFile(*storePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		for h := range seen {
			fmt.Fprintln(f, h)
		}
		f.Close()
	}
	if *cachePath != "" {
		next := map[string]entry{}
		for _, e := range entries {
			next[e.Path] = e
		}
		f, _ := os.Create(*cachePath)
		gob.NewEncoder(f).Encode(next)
		f.Close()
	}

	fmt.Printf("files=%d unique_blobs=%d bytes=%s list=%s hash=%s hashed=%s reused=%d manifest=%s (gzip %s) tree=%s upload=%d blobs/%s\n",
		len(entries), len(uniq), human(total), tList.Round(time.Millisecond), tHash.Round(time.Millisecond),
		human(hashedBytes), reused, human(int64(manifest.Len())), human(int64(gz.Len())), hex.EncodeToString(tree[:6]),
		missingBlobs, human(missingBytes))
}

func human(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.2fGB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1fMB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1fKB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%dB", n)
}
