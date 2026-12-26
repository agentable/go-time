package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadLockValidationAndVersionAlignment(t *testing.T) {
	t.Parallel()

	digest := strings.Repeat("a", 64)
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "malformed JSON", body: `{`, want: "decode"},
		{name: "unknown field", body: `{"other": {}}`, want: "unknown"},
		{name: "missing source", body: `{"iana": {"version": "2026c", "url": "https://example.test/zone.tab", "sha256": "` + digest + `"}}`, want: "cldr_windows"},
		{name: "missing version", body: lockJSON("", "2026c", digest, digest, digest), want: "version"},
		{name: "version mismatch", body: lockJSON("2025b", "2026c", digest, digest, digest), want: "version mismatch"},
		{name: "non HTTPS URL", body: strings.Replace(lockJSON("2026c", "2026c", digest, digest, digest), "https://example.test/zone.tab", "http://example.test/zone.tab", 1), want: "https"},
		{name: "URL without source file", body: strings.Replace(lockJSON("2026c", "2026c", digest, digest, digest), "https://example.test/zone.tab", "https://example.test/", 1), want: "source file"},
		{name: "invalid SHA-256 length", body: lockJSON("2026c", "2026c", "not-a-digest", digest, digest), want: "sha256"},
		{name: "invalid SHA-256 hex", body: lockJSON("2026c", "2026c", strings.Repeat("g", 64), digest, digest), want: "sha256"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "sources.json")
			if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
				t.Fatalf("WriteFile(): %v", err)
			}
			_, err := loadLock(path)
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.want)) {
				t.Fatalf("loadLock() error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestRunIANAMatchesGoldenAndRejectsInvalid(t *testing.T) {
	t.Parallel()

	input, err := os.ReadFile("testdata/zone.tab")
	if err != nil {
		t.Fatalf("ReadFile(zone.tab): %v", err)
	}
	want, err := os.ReadFile("testdata/catalog.golden.go")
	if err != nil {
		t.Fatalf("ReadFile(golden): %v", err)
	}
	dir := t.TempDir()
	digest := fmt.Sprintf("%x", sha256.Sum256(input))
	lockPath := writeTestLock(t, dir, "2026c", "2026c", digest, strings.Repeat("1", 64), strings.Repeat("2", 64))

	for _, name := range []string{"local-one.txt", "local-two.txt"} {
		inPath := filepath.Join(dir, name)
		if err := os.WriteFile(inPath, input, 0o600); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, name+".go")
		if err := run("iana", inPath, lockPath, out); err != nil {
			t.Fatalf("run(iana, %s): %v", name, err)
		}
		got, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("generated artifact differs from golden\ngot:\n%s\nwant:\n%s", got, want)
		}
		if _, err := parser.ParseFile(token.NewFileSet(), out, got, parser.AllErrors); err != nil {
			t.Fatalf("invalid Go: %v", err)
		}
	}

	// Checksum mismatch leaves existing output untouched.
	badLock := writeTestLock(t, dir, "2026c", "2026c", strings.Repeat("0", 64), strings.Repeat("1", 64), strings.Repeat("2", 64))
	out := filepath.Join(dir, "unchanged.go")
	if err := os.WriteFile(out, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run("iana", filepath.Join(dir, "local-one.txt"), badLock, out); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("run(iana mismatch) = %v, want SHA-256 error", err)
	}
	if got, _ := os.ReadFile(out); string(got) != "keep" {
		t.Fatalf("output modified on mismatch: %q", got)
	}
	if _, err := readZoneTab(filepath.Join(dir, "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("readZoneTab(missing) = %v, want fs.ErrNotExist", err)
	}
}

func TestRunWindowsMatchesGoldenAndRejectsMalformed(t *testing.T) {
	t.Parallel()

	input, err := os.ReadFile("testdata/windowsZones.xml")
	if err != nil {
		t.Fatalf("ReadFile(windowsZones.xml): %v", err)
	}
	want, err := os.ReadFile("testdata/windows.golden.go")
	if err != nil {
		t.Fatalf("ReadFile(golden): %v", err)
	}
	dir := t.TempDir()
	digest := fmt.Sprintf("%x", sha256.Sum256(input))
	lockPath := writeTestLock(t, dir, "2026c", "2026c", strings.Repeat("1", 64), digest, strings.Repeat("2", 64))
	inPath := filepath.Join(dir, "windowsZones.xml")
	if err := os.WriteFile(inPath, input, 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "windows.go")
	if err := run("windows", inPath, lockPath, out); err != nil {
		t.Fatalf("run(windows): %v", err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("generated artifact differs from golden\ngot:\n%s\nwant:\n%s", got, want)
	}

	for _, tc := range []struct{ name, xml, want string }{
		{"malformed XML", `<supplementalData>`, "decode XML"},
		{"duplicate", `<supplementalData><windowsZones><mapTimezones><mapZone other="D" territory="001" type="Etc/UTC"/><mapZone other="D" territory="001" type="Europe/London"/></mapTimezones></windowsZones></supplementalData>`, "duplicate"},
		{"multiple targets", `<supplementalData><windowsZones><mapTimezones><mapZone other="B" territory="001" type="A B"/></mapTimezones></windowsZones></supplementalData>`, "exactly one IANA"},
		{"non-001 only", `<supplementalData><windowsZones><mapTimezones><mapZone other="R" territory="CA" type="America/Toronto"/></mapTimezones></windowsZones></supplementalData>`, "no territory 001"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := decodeMappings(strings.NewReader(tc.xml)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("decodeMappings() = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestRunVerifyCheckedInSources(t *testing.T) {
	t.Parallel()
	if err := run("verify", "../zoneinfo.zip", "../sources.json", ""); err != nil {
		t.Fatalf("run(verify) error = %v", err)
	}
	if err := run("unknown", "", "../sources.json", ""); err == nil {
		t.Fatal("run(unknown) = nil, want error")
	}
}

func writeTestLock(t *testing.T, dir, ianaVer, ziVer, ianaSHA, cldrSHA, ziSHA string) string {
	t.Helper()
	path := filepath.Join(dir, fmt.Sprintf("sources-%s-%s.json", ianaVer, ianaSHA[:8]))
	if err := os.WriteFile(path, []byte(lockJSON(ianaVer, ziVer, ianaSHA, cldrSHA, ziSHA)), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func lockJSON(ianaVer, ziVer, ianaSHA, cldrSHA, ziSHA string) string {
	return fmt.Sprintf(`{
  "iana": {"version": %q, "url": "https://example.test/zone.tab", "sha256": %q},
  "cldr_windows": {"version": "release-48-1", "url": "https://example.test/windowsZones.xml", "sha256": %q},
  "zoneinfo": {"version": %q, "url": "https://example.test/zoneinfo.zip", "sha256": %q}
}`, ianaVer, ianaSHA, cldrSHA, ziVer, ziSHA)
}
