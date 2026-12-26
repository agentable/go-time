package zone

import (
	"archive/zip"
	"fmt"
	"io"
	"sync"
)

const maxTZifSize = 10 << 20

// A bundled entry owns its cache slot. Only names in the archive can be
// cached, and unrelated names can be loaded concurrently.
type bundledEntry struct {
	file  *zip.File
	once  sync.Once
	rules *Rules
	err   error
}

// Load returns the immutable snapshot for an exact bundled IANA name or UTC.
func Load(name string) (*Rules, error) {
	if name == "UTC" {
		return UTCRules, nil
	}
	idx, err := bundledIndex()
	if err != nil {
		return nil, err
	}
	entry := idx.files[name]
	if entry == nil {
		return nil, fmt.Errorf("unknown IANA zone name %q", name)
	}
	entry.once.Do(func() {
		data, err := entry.read()
		if err != nil {
			entry.err = err
			return
		}
		entry.rules, entry.err = loadRules(entry.file.Name, data, false)
	})
	return entry.rules, entry.err
}

func (entry *bundledEntry) read() ([]byte, error) {
	file, err := entry.file.Open()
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
