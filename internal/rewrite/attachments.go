package rewrite

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const attachmentsDir = "attachments"

// writeAttachments stores the images attached to a reopen comment under
// .ai-context/rewrite/attachments/<card>/ and returns their paths relative to
// the board directory. Names are reduced to a safe base name, so a caller can
// never write outside the attachment folder.
func writeAttachments(root, cardID string, images []Attachment) ([]string, error) {
	if len(images) == 0 {
		return nil, nil
	}
	dir := filepath.Join(Dir(root), attachmentsDir, slug(cardID))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(images))
	for i, img := range images {
		if len(img.Data) == 0 {
			continue
		}
		name := safeFileName(img.Name)
		if name == "" {
			name = fmt.Sprintf("image-%d.png", i+1)
		}
		dest := uniquePath(dir, name)
		if err := os.WriteFile(dest, img.Data, 0o600); err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(Dir(root), dest)
		if err != nil {
			rel = dest
		}
		paths = append(paths, filepath.ToSlash(rel))
	}
	return paths, nil
}

// uniquePath returns dir/name, or dir/<stem>-<n><ext> if that file already
// exists, so an earlier attachment is never overwritten.
func uniquePath(dir, name string) string {
	dest := filepath.Join(dir, name)
	if !fileExists(dest) {
		return dest
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 2; ; n++ {
		dest = filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, n, ext))
		if !fileExists(dest) {
			return dest
		}
	}
}

// safeFileName reduces a name to a safe base name of [A-Za-z0-9._-]. It returns
// "" when nothing usable is left.
func safeFileName(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	if name == "." || name == ".." || name == string(filepath.Separator) {
		return ""
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), ".-")
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
