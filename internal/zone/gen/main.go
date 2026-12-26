// Command gen verifies locked upstream timezone inputs and generates
// internal/zone/catalog.go (IANA) or internal/zone/windows.go (CLDR Windows).
//
// Run from the repository root:
//
//	go run ./internal/zone/gen -target=iana -input=/path/to/zone.tab
//	go run ./internal/zone/gen -target=windows -input=/path/to/windowsZones.xml
//	go run ./internal/zone/gen -target=verify -input=internal/zone/zoneinfo.zip
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"io"
	"net/url"
	"os"
	pathpkg "path"
	"slices"
	"strings"
)

type source struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
}

type lockFile struct {
	IANA        source `json:"iana"`
	CLDRWindows source `json:"cldr_windows"`
	Zoneinfo    source `json:"zoneinfo"`
}

type mapping struct {
	windows string
	iana    string
}

func main() {
	var target, inputPath, lockPath, outPath string
	flag.StringVar(&target, "target", "", "generation target: iana, windows, or verify")
	flag.StringVar(&inputPath, "input", "", "path to locked upstream source file")
	flag.StringVar(&lockPath, "source-lock", "internal/zone/sources.json", "path to timezone generator source lock")
	flag.StringVar(&outPath, "out", "", "output Go file (defaults to internal/zone/catalog.go or windows.go)")
	flag.Parse()

	if err := run(target, inputPath, lockPath, outPath); err != nil {
		fmt.Fprintf(os.Stderr, "gen: %v\n", err)
		os.Exit(1)
	}
}

func run(target, inputPath, lockPath, outPath string) error {
	switch target {
	case "iana":
		if outPath == "" {
			outPath = "internal/zone/catalog.go"
		}
		return runIANA(inputPath, lockPath, outPath)
	case "windows":
		if outPath == "" {
			outPath = "internal/zone/windows.go"
		}
		return runWindows(inputPath, lockPath, outPath)
	case "verify":
		return runVerify(inputPath, lockPath)
	default:
		return fmt.Errorf("-target must be iana, windows, or verify (got %q)", target)
	}
}

func runVerify(zoneinfoPath, lockPath string) error {
	if zoneinfoPath == "" {
		zoneinfoPath = "internal/zone/zoneinfo.zip"
	}
	lock, err := loadLock(lockPath)
	if err != nil {
		return err
	}
	if err := lock.Zoneinfo.verify(zoneinfoPath); err != nil {
		return fmt.Errorf("verify zoneinfo archive: %w", err)
	}
	return nil
}

func runIANA(zoneTabPath, lockPath, outPath string) error {
	if zoneTabPath == "" {
		return errors.New("-input is required")
	}
	lock, err := loadLock(lockPath)
	if err != nil {
		return err
	}
	if err := lock.IANA.verify(zoneTabPath); err != nil {
		return fmt.Errorf("verify IANA source: %w", err)
	}
	zones, err := readZoneTab(zoneTabPath)
	if err != nil {
		return err
	}
	src, err := renderIANA(lock.IANA.Version, lock.IANA.filename(), zones)
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, src, 0o644) //nolint:gosec // Generated Go source uses repository file permissions.
}

func runWindows(xmlPath, lockPath, outPath string) error {
	if xmlPath == "" {
		return errors.New("-input is required")
	}
	lock, err := loadLock(lockPath)
	if err != nil {
		return err
	}
	if err := lock.CLDRWindows.verify(xmlPath); err != nil {
		return fmt.Errorf("verify CLDR source: %w", err)
	}
	mappings, err := readMappings(xmlPath)
	if err != nil {
		return err
	}
	src, err := renderWindows(lock.CLDRWindows.Version, lock.CLDRWindows.filename(), mappings)
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, src, 0o644) //nolint:gosec // Generated Go source uses repository file permissions.
}

func loadLock(path string) (lockFile, error) {
	data, err := os.ReadFile(path) //nolint:gosec // The maintainer explicitly selects the source lock.
	if err != nil {
		return lockFile{}, fmt.Errorf("read source lock: %w", err)
	}
	var lock lockFile
	if err := json.Unmarshal(data, &lock, json.RejectUnknownMembers(true)); err != nil {
		return lockFile{}, fmt.Errorf("decode source lock: %w", err)
	}
	if err := lock.IANA.validate("iana"); err != nil {
		return lockFile{}, err
	}
	if err := lock.CLDRWindows.validate("cldr_windows"); err != nil {
		return lockFile{}, err
	}
	if err := lock.Zoneinfo.validate("zoneinfo"); err != nil {
		return lockFile{}, err
	}
	if lock.IANA.Version != lock.Zoneinfo.Version {
		return lockFile{}, fmt.Errorf("source lock version mismatch: iana=%q != zoneinfo=%q", lock.IANA.Version, lock.Zoneinfo.Version)
	}
	return lock, nil
}

func (s source) verify(path string) error {
	data, err := os.ReadFile(path) //nolint:gosec // The maintainer explicitly selects the generator input.
	if err != nil {
		return fmt.Errorf("read locked source: %w", err)
	}
	got := fmt.Sprintf("%x", sha256.Sum256(data))
	if !strings.EqualFold(got, s.SHA256) {
		return fmt.Errorf("source SHA-256 = %s, want %s", got, s.SHA256)
	}
	return nil
}

func (s source) filename() string {
	u, _ := url.Parse(s.URL)
	return pathpkg.Base(u.Path)
}

func (s source) validate(name string) error {
	if s.Version == "" {
		return fmt.Errorf("source lock %s version is required", name)
	}
	u, err := url.Parse(s.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("source lock %s URL must be an absolute https URL", name)
	}
	if u.Path == "" || strings.HasSuffix(u.Path, "/") || pathpkg.Base(u.Path) == "." {
		return fmt.Errorf("source lock %s URL must identify a source file", name)
	}
	if len(s.SHA256) != sha256.Size*2 {
		return fmt.Errorf("source lock %s sha256 must contain 64 hexadecimal characters", name)
	}
	if _, err := hex.DecodeString(s.SHA256); err != nil {
		return fmt.Errorf("source lock %s sha256 is invalid: %w", name, err)
	}
	return nil
}

func readZoneTab(path string) (zones []string, err error) {
	f, err := os.Open(path) //nolint:gosec // The caller intentionally selects the local IANA zone.tab file.
	if err != nil {
		return nil, fmt.Errorf("open zone.tab: %w", err)
	}
	defer func() {
		if closeErr := f.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close zone.tab: %w", closeErr)
		}
	}()

	seen := map[string]bool{"UTC": true}
	zones = []string{"UTC"}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			return nil, fmt.Errorf("invalid zone.tab line %q", line)
		}
		zone := fields[2]
		if seen[zone] {
			continue
		}
		seen[zone] = true
		zones = append(zones, zone)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan zone.tab: %w", err)
	}
	slices.Sort(zones)
	return zones, nil
}

func renderIANA(version, sourceFilename string, zones []string) ([]byte, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "// Code generated by internal/zone/gen; DO NOT EDIT.\n")
	fmt.Fprintf(&b, "// Source: IANA tzdb %s %s.\n", version, sourceFilename)
	fmt.Fprintf(&b, "\npackage zone\n\n")
	fmt.Fprintf(&b, "// CatalogVersion is the IANA tzdb version used to generate Zones.\n")
	fmt.Fprintf(&b, "const CatalogVersion = %q\n\n", version)
	fmt.Fprintf(&b, "// Zones is a sorted list of IANA timezone identifiers embedded at build time.\n")
	fmt.Fprintf(&b, "// Callers must not mutate this slice.\n")
	fmt.Fprintf(&b, "var Zones = []string{\n")
	for _, zone := range zones {
		fmt.Fprintf(&b, "\t%q,\n", zone)
	}
	fmt.Fprintf(&b, "}\n")

	src, err := format.Source(b.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format generated source: %w", err)
	}
	return src, nil
}

func readMappings(path string) (mappings []mapping, err error) {
	f, err := os.Open(path) //nolint:gosec // The maintainer explicitly selects the pinned CLDR source.
	if err != nil {
		return nil, fmt.Errorf("open windowsZones.xml: %w", err)
	}
	defer func() {
		if closeErr := f.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close windowsZones.xml: %w", closeErr)
		}
	}()

	return decodeMappings(f)
}

func decodeMappings(r io.Reader) ([]mapping, error) {
	var doc struct {
		XMLName      xml.Name `xml:"supplementalData"`
		WindowsZones struct {
			MapTimezones struct {
				Entries []struct {
					Other     string `xml:"other,attr"`
					Territory string `xml:"territory,attr"`
					Type      string `xml:"type,attr"`
				} `xml:"mapZone"`
			} `xml:"mapTimezones"`
		} `xml:"windowsZones"`
	}
	if err := xml.NewDecoder(r).Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode XML: %w", err)
	}

	seen := make(map[string]bool)
	var mappings []mapping
	for _, entry := range doc.WindowsZones.MapTimezones.Entries {
		if entry.Other == "" {
			return nil, errors.New("mapZone missing other attribute")
		}
		if entry.Territory == "" {
			return nil, fmt.Errorf("mapZone %q missing territory attribute", entry.Other)
		}
		if entry.Type == "" {
			return nil, fmt.Errorf("mapZone %q missing type attribute", entry.Other)
		}
		if entry.Territory != "001" {
			continue
		}

		targets := strings.Fields(entry.Type)
		if len(targets) != 1 {
			return nil, fmt.Errorf("mapZone %q territory 001 must contain exactly one IANA target", entry.Other)
		}
		if seen[entry.Other] {
			return nil, fmt.Errorf("duplicate territory 001 mapping for %q", entry.Other)
		}
		seen[entry.Other] = true
		mappings = append(mappings, mapping{windows: entry.Other, iana: targets[0]})
	}
	if len(mappings) == 0 {
		return nil, errors.New("no territory 001 mappings found")
	}
	slices.SortFunc(mappings, func(a, b mapping) int { return strings.Compare(a.windows, b.windows) })
	return mappings, nil
}

func renderWindows(cldrRelease, sourceFilename string, mappings []mapping) ([]byte, error) {
	var b bytes.Buffer
	fmt.Fprintln(&b, "// Code generated by internal/zone/gen; DO NOT EDIT.")
	fmt.Fprintf(&b, "// Source: Unicode CLDR %s %s, territory %q.\n", cldrRelease, sourceFilename, "001")
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "package zone")
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "// WindowsToIANA maps Windows timezone names to CLDR's territory 001 IANA defaults.")
	fmt.Fprintln(&b, "var WindowsToIANA = map[string]string{")
	for _, entry := range mappings {
		fmt.Fprintf(&b, "\t%q: %q,\n", entry.windows, entry.iana)
	}
	fmt.Fprintln(&b, "}")

	src, err := format.Source(b.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format generated source: %w", err)
	}
	return src, nil
}
