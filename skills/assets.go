// Package skills embeds Context Forge's canonical skill and supporting references.
package skills

import (
	"embed"
	"io/fs"
	"strings"
)

//go:embed ctxforge-analyze
var bundle embed.FS

// Files returns skill-relative paths and contents. The embed filesystem is read-only.
func Files() (map[string][]byte, error) {
	files := map[string][]byte{}
	err := fs.WalkDir(bundle, "ctxforge-analyze", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		data, err := bundle.ReadFile(path)
		if err != nil {
			return err
		}
		files[strings.TrimPrefix(path, "ctxforge-analyze/")] = data
		return nil
	})
	return files, err
}
