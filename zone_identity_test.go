package gotime

import (
	"archive/zip"
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestZoneRejectsLocalIdentity(t *testing.T) {
	t.Parallel()
	for _, load := range []func(string) (Zone, error){LoadZone, ResolveZone} {
		_, err := load("Local")
		var detail *TimeError
		if !errors.Is(err, ErrInvalidZone) || !errors.As(err, &detail) || detail.Hint == "" {
			t.Errorf("Local: %v", err)
		}
	}
	z := MustLoadZone("Asia/Tokyo")
	original := z
	err := json.Unmarshal([]byte(`"Local"`), &z)
	if !errors.Is(err, ErrInvalidZone) || !z.Equal(original) {
		t.Errorf("zone decode: %v %v", z, err)
	}
	i, _ := ParseInstant("2026-01-01T00:00:00Z")
	dt, err := i.In(original)
	if err != nil {
		t.Fatal(err)
	}
	before := dt
	err = json.Unmarshal([]byte(`{"instant":"2026-01-01T00:00:00Z","zone":"Local"}`), &dt)
	if !errors.Is(err, ErrInvalidZone) || !dt.Equal(before) || !dt.Zone().Equal(before.Zone()) {
		t.Errorf("datetime decode: %v %v", dt, err)
	}
	for _, id := range []string{"UTC", "US/Eastern", "Etc/UTC"} {
		if _, err := LoadZone(id); err != nil {
			t.Errorf("%s: %v", id, err)
		}
	}
}

func TestZoneNamedIdentity(t *testing.T) {
	t.Parallel()
	original := MustLoadZone("Asia/Tokyo")
	instant := InstantFromStd(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	before, err := instant.In(original)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Not/IANA", "UTC+8", "+08:00", "Local", "asia/tokyo", "us/eastern", "etc/utc", "utc"} {
		assertInvalid := func(err error) {
			t.Helper()
			var detail *TimeError
			if !errors.Is(err, ErrInvalidZone) || !errors.As(err, &detail) || detail.Hint == "" {
				t.Errorf("%s: want invalid zone diagnostic, got %v", name, err)
			}
		}
		_, err := LoadZone(name)
		assertInvalid(err)
		if name == "Not/IANA" || name == "UTC+8" || name == "+08:00" || name == "Local" {
			_, err := ResolveZone(name)
			assertInvalid(err)
		}
		z := original
		assertInvalid(json.Unmarshal([]byte(fmt.Sprintf("%q", name)), &z))
		if !z.Equal(original) {
			t.Errorf("%s changed Zone on failure", name)
		}
		dt := before
		assertInvalid(json.Unmarshal([]byte(fmt.Sprintf(`{"instant":"2026-01-01T00:00:00Z","zone":%q}`, name)), &dt))
		if !dt.Equal(before) || !dt.Zone().Equal(before.Zone()) {
			t.Errorf("%s changed DateTime on failure", name)
		}
	}
	for _, name := range []string{"UTC", "US/Eastern", "Etc/UTC", "Etc/GMT+8", "Asia/Tokyo", "America/New_York"} {
		z, err := LoadZone(name)
		if err != nil || z.ID() != name {
			t.Fatalf("%s: %v %v", name, z, err)
		}
	}
}

func TestNamedZonesIgnoreZoneinfo(t *testing.T) {
	// Start each process with conflicting data before any named lookups.
	for _, tc := range []struct {
		source string
		offset int32
	}{
		{"directory", -12 * 3600},
		{"zip", 14 * 3600},
	} {
		t.Run(tc.source, func(t *testing.T) {
			if os.Getenv("GOTIME_IDENTITY_TEST") == t.Name() {
				checkBundledIdentity(t)
				return
			}
			data := snapshotTZif(nil, nil, []int32{tc.offset}, "")
			path := conflictingZoneinfo(t, tc.source, data)
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$")
			cmd.Env = append(os.Environ(), "GOTIME_IDENTITY_TEST="+t.Name(), "ZONEINFO="+path)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("subprocess: %v\n%s", err, output)
			}
		})
	}
}

func conflictingZoneinfo(t *testing.T, source string, data []byte) string {
	t.Helper()
	dir := t.TempDir()
	names := []string{"America/New_York", "Not/IANA"}
	if source == "directory" {
		for _, name := range names {
			path := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}

	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	for _, name := range names {
		entry, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "rules.zip")
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func concurrentFirstLoad(t *testing.T, id string) Zone {
	t.Helper()
	var zones [32]Zone
	var ready, done sync.WaitGroup
	start := make(chan struct{})
	ready.Add(len(zones))
	for i := range zones {
		done.Go(func() {
			ready.Done()
			<-start
			z, err := LoadZone(id)
			if err != nil {
				t.Errorf("worker %d: LoadZone(%q): %v", i, id, err)
				return
			}
			zones[i] = z
		})
	}
	ready.Wait()
	close(start)
	done.Wait()

	first := zones[0]
	for i, z := range zones {
		if z.ID() != id || z.Location() != first.Location() {
			t.Fatalf("worker %d: got %q at %p, want %q at %p", i, z.ID(), z.Location(), id, first.Location())
		}
	}
	return first
}

func checkBundledIdentity(t *testing.T) {
	t.Helper()
	const id = "America/New_York"
	z := concurrentFirstLoad(t, id)
	if _, err := LoadZone("Not/IANA"); !errors.Is(err, ErrInvalidZone) {
		t.Errorf("unknown name: %v, want ErrInvalidZone", err)
	}
	mapped, err := ResolveZone("Eastern Standard Time")
	if err != nil || !mapped.Equal(z) {
		t.Fatalf("mapped zone = %v, %v, want %v", mapped, err, z)
	}
	var decoded Zone
	if err := decoded.UnmarshalText([]byte(id)); err != nil || !decoded.Equal(z) {
		t.Fatalf("zone text = %v, %v, want %v", decoded, err, z)
	}
	for _, tc := range []struct{ instant, want string }{
		{"2026-01-01T05:30:00Z", "2026-01-01T00:30:00-05:00"},
		{"2026-07-01T05:30:00Z", "2026-07-01T01:30:00-04:00"},
		{"9999-12-31T12:00:00Z", "9999-12-31T07:00:00-05:00"},
	} {
		input := fmt.Sprintf(`{"instant":%q,"zone":%q}`, tc.instant, id)
		var dt DateTime
		if err := json.Unmarshal([]byte(input), &dt); err != nil || !dt.Zone().Equal(z) || dt.String() != tc.want {
			t.Fatalf("decode %s = %v, %v, want %s", input, dt, err, tc.want)
		}
		if out, err := json.Marshal(dt); err != nil || string(out) != input {
			t.Errorf("re-encode = %s, %v, want %s", out, err, input)
		}
	}
}

func TestResolveZoneLinkSpelling(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ input, want string }{
		{"asia/tokyo", "Asia/Tokyo"}, {"us/eastern", "US/Eastern"},
		{"etc/utc", "Etc/UTC"}, {"utc", "UTC"},
		{"US/Eastern", "US/Eastern"}, {"Tokyo Standard Time", "Asia/Tokyo"},
	} {
		z, err := ResolveZone(tc.input)
		if err != nil || z.ID() != tc.want {
			t.Errorf("%s: ID=%s err=%v, want %s", tc.input, z.ID(), err, tc.want)
		}
	}
}
