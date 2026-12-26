package zone

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const maxTZifSize = 10 << 20

var (
	zoneinfo = sync.OnceValue(func() string { return os.Getenv("ZONEINFO") })

	// zoneinfoZip caches an open *zip.Reader when ZONEINFO points to a .zip file
	// so named lookups do not re-parse the ZIP central directory on every load.
	zoneinfoZip = sync.OnceValues(func() (*zip.ReadCloser, error) {
		src := zoneinfo()
		if !strings.HasSuffix(src, ".zip") {
			return nil, nil
		}
		return zip.OpenReader(src)
	})

	// namedRulesCache caches immutable *Rules for canonical names validated
	// against bundledIndex().files (bounded to ~598 entries). Each slot uses a
	// per-key sync.Once for singleflight deduplication on cold loads.
	namedRulesCache sync.Map // map[string]*namedLoadEntry
)

type namedLoadEntry struct {
	once  sync.Once
	rules *Rules
	err   error
}

// Load returns the process-cached immutable TZif rule snapshot for an exact
// IANA name present in the bundled archive (or "UTC").
func Load(name string) (*Rules, error) {
	if name == "UTC" {
		return UTCRules, nil
	}
	idx, err := bundledIndex()
	if err != nil {
		return nil, err
	}
	if _, ok := idx.files[name]; !ok {
		return nil, fmt.Errorf("unknown IANA zone name %q", name)
	}
	v, ok := namedRulesCache.Load(name)
	if !ok {
		v, _ = namedRulesCache.LoadOrStore(name, &namedLoadEntry{})
	}
	entry := v.(*namedLoadEntry)
	entry.once.Do(func() {
		entry.rules, entry.err = loadNamedUncached(name)
	})
	return entry.rules, entry.err
}

func loadNamedUncached(name string) (*Rules, error) {
	var firstErr error
	if src := zoneinfo(); src != "" {
		var data []byte
		var err error
		if strings.HasSuffix(src, ".zip") {
			data, err = readZoneinfoZip(name)
		} else {
			data, err = readZoneFile(src, name)
		}
		if err == nil {
			var rules *Rules
			rules, err = loadRules(name, data, false)
			if err == nil {
				return rules, nil
			}
		}
		if !errors.Is(err, fs.ErrNotExist) {
			firstErr = err
		}
	}
	for _, dir := range defaultZoneDirs {
		data, err := readZoneFile(dir, name)
		if err == nil {
			var rules *Rules
			rules, err = loadRules(name, data, false)
			if err == nil {
				return rules, nil
			}
		}
		if firstErr == nil && !errors.Is(err, fs.ErrNotExist) {
			firstErr = err
		}
	}
	rules, err := loadBundledRules(name)
	if err == nil {
		return rules, nil
	}
	if firstErr != nil {
		return nil, firstErr
	}
	return nil, fmt.Errorf("load time zone %q: %w", name, err)
}

var defaultZoneDirs = [...]string{
	"/usr/share/zoneinfo",
	"/usr/share/lib/zoneinfo",
	"/usr/lib/locale/TZ",
	"/etc/zoneinfo",
}

func readZoneinfoZip(name string) ([]byte, error) {
	archive, err := zoneinfoZip()
	if err != nil {
		return nil, err
	}
	if archive == nil {
		return nil, fs.ErrNotExist
	}
	file, err := archive.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	return readTZif(file)
}

func loadSources(name string, sources []string) (*Rules, error) {
	var firstErr error
	for _, source := range sources {
		if source == "" {
			continue
		}
		data, err := readZone(source, name)
		if err == nil {
			var rules *Rules
			rules, err = loadRules(name, data, false)
			if err == nil {
				return rules, nil
			}
		}
		if firstErr == nil && !errors.Is(err, fs.ErrNotExist) {
			firstErr = err
		}
	}
	rules, err := loadBundledRules(name)
	if err == nil {
		return rules, nil
	}
	if firstErr != nil {
		return nil, firstErr
	}
	return nil, fmt.Errorf("load time zone %q: %w", name, err)
}

func readZone(source, name string) ([]byte, error) {
	if strings.HasSuffix(source, ".zip") {
		archive, err := zip.OpenReader(source)
		if archive != nil {
			defer func() { _ = archive.Close() }()
		}
		if err != nil {
			return nil, err
		}
		file, err := archive.Open(name)
		if err != nil {
			return nil, err
		}
		defer func() { _ = file.Close() }()
		return readTZif(file)
	}
	return readZoneFile(source, name)
}

func readZoneFile(dir, name string) ([]byte, error) {
	file, err := os.Open(filepath.Join(dir, name)) //nolint:gosec // Source is trusted configuration; Load validates the relative IANA name.
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	return readTZif(file)
}

func readTZif(reader io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, maxTZifSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxTZifSize {
		return nil, fmt.Errorf("TZif data exceeds %d bytes", maxTZifSize)
	}
	return data, nil
}
