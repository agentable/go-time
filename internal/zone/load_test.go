package zone

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json/v2"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLoadBundledRules(t *testing.T) {
	t.Parallel()
	rules, err := Load("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	civil := time.Date(2050, 1, 15, 12, 0, 0, 0, time.UTC)
	got := ProjectLocalTime(rules, 2050, 1, 15, 12, 0, 0)
	want := civil.Add(-9 * time.Hour)
	if got.Status != DSTNormal || got.Count != 1 || !got.At(0).Equal(want) {
		t.Fatalf("resolution = %v, want %s", got, want)
	}
}

func TestLoadInvalidInput(t *testing.T) {
	for _, name := range []string{"", "Local", "../UTC", "/UTC", `\UTC`, `Test\UTC`, "C:/UTC", "Asia//Tokyo", "Test/Missing"} {
		if _, err := Load(name); err == nil {
			t.Errorf("Load(%q) succeeded", name)
		}
	}
	data := fixedTZif(0)
	for size := range len(data) {
		if _, err := loadRules("Test/Truncated", data[:size], false); err == nil {
			t.Fatalf("accepted truncated TZif at byte %d", size)
		}
	}
	binary.BigEndian.PutUint32(data[32:], ^uint32(0))
	if _, err := loadRules("Test/Counts", data, false); err == nil {
		t.Fatal("accepted transition count beyond data")
	}
	if _, err := readTZif(bytes.NewReader(make([]byte, maxTZifSize+1))); err == nil {
		t.Fatal("accepted oversized TZif")
	}
	for _, lookalike := range []string{"Asia/To\u212Ayo", "A\u017Fia/Tokyo"} {
		if id, _, ok := ResolveLocation(lookalike); ok {
			t.Errorf("ResolveLocation(%q) = %q, want false (non-ASCII fold)", lookalike, id)
		}
	}
}

func fixedTZif(offset int32) []byte {
	data := make([]byte, 54)
	copy(data, "TZif")
	binary.BigEndian.PutUint32(data[36:], 1)
	binary.BigEndian.PutUint32(data[40:], 4)
	binary.BigEndian.PutUint32(data[44:], uint32(offset))
	copy(data[50:], "TST\x00")
	return data
}

func TestBundledRulesProjection(t *testing.T) {
	idx, err := bundledIndex()
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range idx.archive.File {
		if !entry.Mode().IsRegular() {
			continue
		}
		t.Run(entry.Name, func(t *testing.T) {
			id, resolved, ok := ResolveLocation(strings.ToLower(entry.Name))
			if !ok || id != entry.Name {
				t.Fatalf("folded identity = %q, %v; want %q", id, ok, entry.Name)
			}
			rules, err := Load(entry.Name)
			if err != nil {
				t.Fatal(err)
			}
			if rules != resolved {
				t.Fatal("exact and case-insensitive lookup returned distinct snapshots")
			}
			for _, year := range []int{1, 1890, 1970, 2026, 2050, 9998} {
				for _, month := range []time.Month{time.January, time.July, time.December} {
					instant := time.Date(year, month, 31, 12, 34, 56, 0, time.UTC)
					assertForwardCandidate(t, rules, instant)
				}
			}
		})
	}
}

func TestCheckedInProvenanceAndCatalog(t *testing.T) {
	t.Parallel()
	type sourceMeta struct {
		Version string `json:"version"`
		SHA256  string `json:"sha256"`
	}
	type sourceLock struct {
		IANA     sourceMeta `json:"iana"`
		Zoneinfo sourceMeta `json:"zoneinfo"`
	}
	raw, err := os.ReadFile("sources.json")
	if err != nil {
		t.Fatalf("read sources.json: %v", err)
	}
	var lock sourceLock
	if err := json.Unmarshal(raw, &lock); err != nil {
		t.Fatalf("parse sources.json: %v", err)
	}
	if lock.IANA.Version != lock.Zoneinfo.Version {
		t.Fatalf("sources.json version skew: iana=%q != zoneinfo=%q", lock.IANA.Version, lock.Zoneinfo.Version)
	}
	zipData, err := os.ReadFile("zoneinfo.zip")
	if err != nil {
		t.Fatalf("read zoneinfo.zip: %v", err)
	}
	sum := sha256.Sum256(zipData)
	if got := hex.EncodeToString(sum[:]); got != lock.Zoneinfo.SHA256 {
		t.Fatalf("zoneinfo.zip sha256 = %s, want %s", got, lock.Zoneinfo.SHA256)
	}
	if CatalogVersion != lock.IANA.Version {
		t.Fatalf("CatalogVersion = %q, want locked IANA version %q", CatalogVersion, lock.IANA.Version)
	}
	for _, id := range Zones {
		if _, err := Load(id); err != nil {
			t.Errorf("catalog zone %q failed to load: %v", id, err)
		}
	}
}

func assertForwardCandidate(t *testing.T, rules *Rules, instant time.Time) {
	t.Helper()
	civil := instant.In(rules.Location())
	result := ProjectLocalTime(rules, civil.Year(), civil.Month(), civil.Day(), civil.Hour(), civil.Minute(), civil.Second())
	scan := projectLocalTimeScan(rules, time.Date(civil.Year(), civil.Month(), civil.Day(), civil.Hour(), civil.Minute(), civil.Second(), 0, time.UTC))
	if result.Status != scan.Status || result.Count != scan.Count {
		t.Fatalf("fast path diverged from scan for %s (%s): got %+v, scan %+v", rules.ID(), civil, result, scan)
	}
	for i := range result.Count {
		if !result.At(i).Equal(scan.At(i)) {
			t.Fatalf("fast path candidate %d diverged for %s (%s): got %v, scan %v", i, rules.ID(), civil, result.At(i), scan.At(i))
		}
	}
	if !slices.ContainsFunc(result.Slice(), func(candidate time.Time) bool { return candidate.Equal(instant) }) {
		t.Fatalf("lost forward projection %s -> %s: %v", instant, civil, result)
	}
}

func TestProjectLocalTime_FiniteTransitionAtYear0001Epoch(t *testing.T) {
	t.Parallel()

	// Build a minimal TZif v2 file with a single finite transition at
	// 0001-01-01T00:00:00Z (unix = -62135596800) stepping back +01:00 -> +00:00.
	// Go's time.Time.IsZero() returns true for this finite bound (loc != nil),
	// whereas an unbounded ZoneBounds returns zero time.Time{} (loc == nil).
	var buf bytes.Buffer
	writeHeader := func(ver byte, nTx, nType uint32) {
		var h [44]byte
		copy(h[:], "TZif")
		h[4] = ver
		binary.BigEndian.PutUint32(h[32:36], nTx)
		binary.BigEndian.PutUint32(h[36:40], nType)
		binary.BigEndian.PutUint32(h[40:44], 4)
		buf.Write(h[:])
	}
	// v1 empty block
	writeHeader('2', 0, 1)
	buf.Write([]byte{0, 0, 0, 0, 0, 0})
	buf.Write([]byte("TST\x00"))
	// v2 block with 1 64-bit transition at 0001-01-01T00:00:00Z: +3600 -> 0
	writeHeader('2', 1, 2)
	txSec := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	var tx [8]byte
	binary.BigEndian.PutUint64(tx[:], uint64(txSec))
	buf.Write(tx[:])
	buf.WriteByte(1) // transition to type 1 (0s)
	// type 0: +3600s, type 1: 0s
	var tt [6]byte
	binary.BigEndian.PutUint32(tt[0:4], 3600)
	buf.Write(tt[:])
	binary.BigEndian.PutUint32(tt[0:4], 0)
	buf.Write(tt[:])
	buf.Write([]byte("TST\x00"))
	buf.WriteString("\n\n")

	rules, err := loadRules("Test/Year0001Fold", buf.Bytes(), true)
	if err != nil {
		t.Fatalf("loadRules: %v", err)
	}
	// Civil 0001-01-01T00:30:00 occurs twice: 0000-12-31T23:30:00Z (+01:00) and 0001-01-01T00:30:00Z (+00:00).
	got := ProjectLocalTime(rules, 1, time.January, 1, 0, 30, 0)
	scan := projectLocalTimeScan(rules, time.Date(1, time.January, 1, 0, 30, 0, 0, time.UTC))
	if got.Status != DSTAmbiguous || got.Count != 2 {
		t.Fatalf("ProjectLocalTime(0001-01-01 00:30) = %+v (scan=%+v), want DSTAmbiguous with 2 candidates", got, scan)
	}
	for i := range 2 {
		if !got.At(i).Equal(scan.At(i)) {
			t.Fatalf("candidate %d = %v, scan = %v", i, got.At(i), scan.At(i))
		}
	}
}

func TestLoadConcurrentCacheAndSingleflight(t *testing.T) {
	t.Parallel()
	const workers = 32
	results := make([]*Rules, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := range workers {
		go func(idx int) {
			defer wg.Done()
			r, err := Load("Europe/London")
			if err != nil {
				t.Errorf("Load(Europe/London): %v", err)
				return
			}
			results[idx] = r
		}(i)
	}
	wg.Wait()
	for i := 1; i < workers; i++ {
		if results[i] != results[0] {
			t.Fatalf("worker %d returned distinct *Rules pointer, want cached singleton", i)
		}
	}
}

func FuzzRulesProjection(f *testing.F) {
	idx, err := bundledIndex()
	if err != nil {
		f.Fatal(err)
	}
	f.Add(fixedTZif(-1234), int64(0))
	for _, name := range []string{"America/New_York", "Australia/Lord_Howe", "Pacific/Apia"} {
		entry := idx.files[name]
		if entry == nil {
			f.Fatalf("missing bundled zone %q", name)
		}
		data, err := entry.read()
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data, int64(2524608000))
	}
	f.Fuzz(func(t *testing.T, data []byte, seconds int64) {
		rules, err := loadRules("Test/Fuzz", data, true)
		if err != nil {
			return
		}
		// Keep UTC and all int32-offset projections well inside the civil domain.
		instant := time.Unix(seconds%200000000000, 0).UTC()
		assertForwardCandidate(t, rules, instant)
	})
}

func BenchmarkNamedLoad(b *testing.B) {
	if _, err := Load("America/New_York"); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Load("America/New_York"); err != nil {
			b.Fatal(err)
		}
	}
}
