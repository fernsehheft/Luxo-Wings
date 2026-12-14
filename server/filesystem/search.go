package filesystem

import (
	"context"
	"path"
	"strings"
	"time"

	"github.com/fernsehheft/Luxo-Wings/internal/ufs"
)

// SearchResult is a single match of a file search. Path is relative to the
// server's root directory and always starts with a slash.
type SearchResult struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Directory bool   `json:"directory"`
	Modified  string `json:"modified"`
}

// maxSearchVisited limits how many entries a single search may look at, so a
// search in a huge directory tree cannot keep the disk busy for minutes.
const maxSearchVisited = 200_000

// Search walks the directory tree below dir and returns every file or folder
// whose name contains pattern (case-insensitive). Symbolic links are not
// followed. At most limit results are returned; truncated is true if the
// search stopped early (limit reached, too many entries, or ctx cancelled).
func (fs *Filesystem) Search(ctx context.Context, dir, pattern string, limit int) (results []SearchResult, truncated bool, err error) {
	needle := strings.ToLower(strings.TrimSpace(pattern))
	results = []SearchResult{}
	if needle == "" {
		return results, false, nil
	}
	root := path.Clean("/" + dir)
	visited := 0

	err = ufs.WalkDir(fs.unixFS.UnixFS, root, func(p string, d ufs.DirEntry, err error) error {
		if ctx.Err() != nil {
			truncated = true
			return ufs.SkipAll
		}
		if err != nil {
			// The start directory must exist, unreadable sub-directories are skipped.
			if p == root {
				return err
			}
			return ufs.SkipDir
		}
		if p == root {
			return nil
		}
		visited++
		if visited > maxSearchVisited {
			truncated = true
			return ufs.SkipAll
		}
		if !strings.Contains(strings.ToLower(d.Name()), needle) {
			return nil
		}
		if len(results) >= limit {
			truncated = true
			return ufs.SkipAll
		}
		r := SearchResult{
			Path:      path.Clean("/" + p),
			Name:      d.Name(),
			Directory: d.IsDir(),
		}
		// Lstat by path: the directory handle behind d.Info() is already closed while walking.
		if info, err := fs.unixFS.Lstat(p); err == nil && info != nil {
			r.Size = info.Size()
			r.Modified = info.ModTime().Format(time.RFC3339)
		}
		results = append(results, r)
		return nil
	})
	return results, truncated, err
}
