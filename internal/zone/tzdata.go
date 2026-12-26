package zone

import (
	"archive/zip"
	_ "embed"
	"strings"
	"sync"
)

// See zoneinfo.md and sources.json for provenance and update instructions.
//
//go:embed zoneinfo.zip
var bundledTZif string

type bundledZoneIndex struct {
	archive *zip.Reader
	files   map[string]*bundledEntry
	folded  map[string]string
}

var bundledIndex = sync.OnceValues(func() (*bundledZoneIndex, error) {
	archive, err := zip.NewReader(strings.NewReader(bundledTZif), int64(len(bundledTZif)))
	if err != nil {
		return nil, err
	}
	entries := make([]bundledEntry, len(archive.File))
	files := make(map[string]*bundledEntry, len(archive.File))
	folded := make(map[string]string, len(archive.File))
	for i, entry := range archive.File {
		if !entry.Mode().IsRegular() {
			continue
		}
		entries[i].file = entry
		files[entry.Name] = &entries[i]
		if lower, ok := asciiLower(entry.Name); ok {
			folded[lower] = entry.Name
		}
	}
	return &bundledZoneIndex{
		archive: archive,
		files:   files,
		folded:  folded,
	}, nil
})

func asciiLower(s string) (string, bool) {
	hasUpper := false
	for i := range len(s) {
		b := s[i]
		if b >= 0x80 {
			return "", false
		}
		if b >= 'A' && b <= 'Z' {
			hasUpper = true
		}
	}
	if !hasUpper {
		return s, true
	}
	buf := make([]byte, len(s))
	for i := range len(s) {
		b := s[i]
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		buf[i] = b
	}
	return string(buf), true
}
