package zone

import (
	"archive/zip"
	_ "embed"
	"io/fs"
	"strings"
	"sync"
)

// See zoneinfo.md and sources.json for provenance and update instructions.
//
//go:embed zoneinfo.zip
var bundledTZif string

type bundledZoneIndex struct {
	archive *zip.Reader
	files   map[string]*zip.File
	folded  map[string]string
}

var bundledIndex = sync.OnceValues(func() (*bundledZoneIndex, error) {
	archive, err := zip.NewReader(strings.NewReader(bundledTZif), int64(len(bundledTZif)))
	if err != nil {
		return nil, err
	}
	files := make(map[string]*zip.File, len(archive.File))
	folded := make(map[string]string, len(archive.File))
	for _, entry := range archive.File {
		if !entry.Mode().IsRegular() {
			continue
		}
		files[entry.Name] = entry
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

// bundledRulesCache caches immutable *Rules parsed from the compile-time
// embedded zoneinfo.zip. Keys are strictly verified members of bundledIndex.files,
// bounding cache size to the finite bundled archive. Host and ZONEINFO sources
// are never cached here so file replacements take effect on subsequent loads.
var bundledRulesCache sync.Map // map[string]*Rules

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

func readBundledZone(name string) ([]byte, error) {
	idx, err := bundledIndex()
	if err != nil {
		return nil, err
	}
	entry, ok := idx.files[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	file, err := entry.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	return readTZif(file)
}

func loadBundledRules(name string) (*Rules, error) {
	idx, err := bundledIndex()
	if err != nil {
		return nil, err
	}
	entry, ok := idx.files[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	if cached, ok := bundledRulesCache.Load(name); ok {
		return cached.(*Rules), nil
	}
	file, err := entry.Open()
	if err != nil {
		return nil, err
	}
	data, err := readTZif(file)
	_ = file.Close()
	if err != nil {
		return nil, err
	}
	rules, err := loadRules(name, data)
	if err != nil {
		return nil, err
	}
	actual, _ := bundledRulesCache.LoadOrStore(name, rules)
	return actual.(*Rules), nil
}
