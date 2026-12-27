package gotime

import (
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestDateTimeConstructionAndWireDomains(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		year      int
		month     time.Month
		day, hour int
		zone      string
	}{{0, time.January, 1, 0, "Asia/Tokyo"}, {9999, time.December, 31, 23, "America/New_York"}} {
		d, err := NewDate(tc.year, tc.month, tc.day)
		if err != nil {
			t.Fatal(err)
		}
		clock, err := NewTime(tc.hour, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		dt, err := NewDateTime(d, clock, MustLoadZone(tc.zone))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := json.Marshal(dt); !errors.Is(err, ErrOverflow) {
			t.Errorf("%s: %v", dt, err)
		}
	}
}

func TestDateTimeStringOffsetBounds(t *testing.T) {
	t.Parallel()
	instant := UnixNano(0)
	for _, tc := range []struct {
		offset int32
		want   string
	}{
		{-86400, "1970-01-01T00:00:00Z"},
		{-86340, "1969-12-31T00:01:00-23:59"},
		{30, "1970-01-01T00:00:00Z"},
		{86340, "1970-01-01T23:59:00+23:59"},
		{86400, "1970-01-01T00:00:00Z"},
	} {
		z, err := LoadZoneFromTZData("Test/Offset", snapshotTZif(nil, nil, []int32{tc.offset}, ""))
		if err != nil {
			t.Fatal(err)
		}
		dt, err := instant.In(z)
		if err != nil {
			t.Fatal(err)
		}
		text := dt.String()
		if text != tc.want {
			t.Errorf("offset %d: String() = %q, want %q", tc.offset, text, tc.want)
		}
		if got, err := ParseInstant(text); err != nil || !got.Equal(instant) {
			t.Errorf("ParseInstant(%q) = %v, %v, want %v", text, got, err, instant)
		}
	}
}

func TestZoneResolutionShortRulePeriod(t *testing.T) {
	t.Parallel()
	// Six-minute rule period at offset -600 seconds.
	t1 := time.Date(2026, 1, 1, 0, 2, 0, 0, time.UTC).Unix()
	t2 := time.Date(2026, 1, 1, 0, 8, 0, 0, time.UTC).Unix()
	data := snapshotTZif([]int64{t1, t2}, []byte{1, 0}, []int32{0, -600}, "")
	z, err := LoadZoneFromTZData("Test/ShortPeriod", data)
	if err != nil {
		t.Fatal(err)
	}
	local, err := ParseLocalDateTime("2025-12-31T23:55:00")
	if err != nil {
		t.Fatal(err)
	}
	want := []Instant{InstantFromStd(time.Date(2025, 12, 31, 23, 55, 0, 0, time.UTC)), InstantFromStd(time.Date(2026, 1, 1, 0, 5, 0, 0, time.UTC))}
	for _, instant := range want {
		projected, err := instant.In(z)
		if err != nil || projected.Date() != local.Date() || projected.Time() != local.Time() {
			t.Fatalf("fixture oracle mismatch: %v %v", projected, err)
		}
	}
	r := local.Resolve(z)
	if r.Status() != LocalAmbiguous || len(r.Candidates()) != 2 {
		t.Errorf("Resolve: status=%s candidates=%v, want both %v", r.Status(), r.Candidates(), want)
	} else {
		for i, candidate := range r.Candidates() {
			if !candidate.Instant().Equal(want[i]) {
				t.Errorf("candidate %d = %v, want %v", i, candidate, want[i])
			}
		}
	}
	if _, err := r.Only(); !errors.Is(err, ErrDuplicateTime) {
		t.Errorf("Only: %v", err)
	}
	if _, err := ParseDateTime(local.String(), z); !errors.Is(err, ErrDuplicateTime) {
		t.Errorf("ParseDateTime: %v", err)
	}
	if got := Parse(local.String(), WithZone(z)); got.Status() != StatusAmbiguous || len(got.Candidates()) != 2 {
		t.Errorf("Parse: status=%s candidates=%d", got.Status(), len(got.Candidates()))
	}
	if _, err := NewDateTime(local.Date(), local.Time(), z); !errors.Is(err, ErrDuplicateTime) {
		t.Errorf("NewDateTime: %v", err)
	}
	previous, err := ParseDateTime("2025-12-30T23:55:00", z)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := previous.AddPeriod(Days(1)); err != nil || got.Status() != LocalAmbiguous || len(got.Candidates()) != 2 {
		t.Errorf("AddPeriod: %v, %v", got, err)
	}
	_, err = ParseDateTime(local.String(), z)
	var detail *TimeError
	if !errors.As(err, &detail) || detail.Input != local.String() || detail.Hint == "" {
		t.Errorf("typed parse diagnostic: %#v", detail)
	}
}

func TestZoneResolutionFooterOffsets(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, footer string
		month        time.Month
		offset       int
	}{
		{"standard", "<STD>-1:02:03", time.January, 3723},
		{"default_dst", "<STD>-1:02:03<DST>,M3.2.0,M11.1.0", time.July, 7323},
		{"explicit_dst", "STD1:02:03DST-2:30:04,M3.2.0,M11.1.0", time.July, 9004},
		{"negative_standard", "STD1:02:03DST-2:30:04,M3.2.0,M11.1.0", time.January, -3723},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Neither footer offset is in the explicit type table.
			data := snapshotTZif([]int64{0}, []byte{0}, []int32{0}, tc.footer)
			z, err := LoadZoneFromTZData("Test/"+tc.name, data)
			if err != nil {
				t.Fatal(err)
			}
			civil := time.Date(2050, tc.month, 15, 12, 0, 0, 123456789, time.UTC)
			want := civil.Add(-time.Duration(tc.offset) * time.Second)
			assertSnapshotResolution(t, z, civil, []time.Time{want})
		})
	}
}

func snapshotTZif(transitions []int64, indexes []byte, offsets []int32, footer string) []byte {
	var data []byte
	for _, width := range []int{4, 8} {
		header := make([]byte, 44)
		copy(header, "TZif2")
		binary.BigEndian.PutUint32(header[32:], uint32(len(transitions)))
		binary.BigEndian.PutUint32(header[36:], uint32(len(offsets)))
		binary.BigEndian.PutUint32(header[40:], 4)
		data = append(data, header...)
		for _, transition := range transitions {
			if width == 4 {
				data = binary.BigEndian.AppendUint32(data, uint32(transition))
			} else {
				data = binary.BigEndian.AppendUint64(data, uint64(transition))
			}
		}
		data = append(data, indexes...)
		for _, offset := range offsets {
			data = binary.BigEndian.AppendUint32(data, uint32(offset))
			data = append(data, 0, 0)
		}
		data = append(data, "TST\x00"...)
	}
	return append(data, "\n"+footer+"\n"...)
}

func assertSnapshotResolution(t *testing.T, z Zone, civil time.Time, want []time.Time) {
	t.Helper()
	local, err := ParseLocalDateTime(civil.Format("2006-01-02T15:04:05.999999999"))
	if err != nil {
		t.Fatal(err)
	}
	for _, instant := range want {
		projected := instant.In(z.Location())
		if projected.Format("2006-01-02T15:04:05.999999999") != local.String() {
			t.Fatalf("fixture oracle: %s projects to %s, want %s", instant, projected, local)
		}
	}
	r := local.Resolve(z)
	status := LocalResolved
	if len(want) == 0 {
		status = LocalNonexistent
	} else if len(want) > 1 {
		status = LocalAmbiguous
	}
	if r.Status() != status || len(r.Candidates()) != len(want) {
		t.Fatalf("Resolve(%s): %s %v, want %s %v", local, r.Status(), r.Candidates(), status, want)
	}
	for i, candidate := range r.Candidates() {
		if !candidate.Std().Equal(want[i]) || candidate.Date() != local.Date() || candidate.Time() != local.Time() {
			t.Errorf("candidate %d = %v, want %v with original civil fields", i, candidate, want[i])
		}
	}
}

func TestZoneResolutionSnapshotBoundaries(t *testing.T) {
	t.Parallel()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	at := func(minutes int) time.Time { return base.Add(time.Duration(minutes) * time.Minute) }
	data := snapshotTZif([]int64{at(2).Unix(), at(8).Unix(), at(12).Unix(), at(18).Unix()}, []byte{1, 0, 2, 0}, []int32{0, -600, -1200}, "")
	z, err := LoadZoneFromTZData("America/New_York", data)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		civil time.Time
		want  []time.Time
	}{
		{"three_candidates", at(-5).Add(123456789), []time.Time{at(-5).Add(123456789), at(5).Add(123456789), at(15).Add(123456789)}},
		{"overlap_start", at(-8), []time.Time{at(-8), at(2), at(12)}},
		{"overlap_end", at(-2), []time.Time{at(-2)}},
		{"gap_start", at(2), nil},
		{"gap_inside", at(4), nil},
		{"gap_last_nanosecond", at(8).Add(-time.Nanosecond), nil},
		{"gap_end", at(8), []time.Time{at(8)}},
	} {
		t.Run(tc.name, func(t *testing.T) { assertSnapshotResolution(t, z, tc.civil, tc.want) })
	}
	// Distinct snapshots can use the same identifier without affecting each other.
	fresh, err := LoadZoneFromTZData("America/New_York", snapshotTZif(nil, nil, []int32{3600}, ""))
	if err != nil {
		t.Fatal(err)
	}
	if z.Equal(fresh) {
		t.Fatal("same name with different rules must not compare equal")
	}
	assertSnapshotResolution(t, fresh, at(-5), []time.Time{at(-65)})
	assertSnapshotResolution(t, z, at(-5), []time.Time{at(-5), at(5), at(15)})

	// A recorded occurrence keeps its instant even when the new rules change its date.
	recorded := mustDateTimeFromTime(t, at(5), z)
	updated := mustDateTimeIn(t, recorded, fresh)
	if !updated.Instant().Std().Equal(at(5)) || updated.String() != "2026-01-01T01:05:00+01:00" {
		t.Fatalf("projecting %v with updated rules gave %v, want 01:05 on the next day at %v", recorded, updated, at(5))
	}

	for _, tc := range []struct {
		name   string
		offset int32
		civil  time.Time
	}{
		{"positive", 2147483647, time.Date(0, 1, 1, 0, 0, 0, 1, time.UTC)},
		{"negative", -2147483648, time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.UTC)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixed, err := LoadZoneFromTZData("Test/"+tc.name, snapshotTZif(nil, nil, []int32{tc.offset}, ""))
			if err != nil {
				t.Fatal(err)
			}
			want := tc.civil.Add(-time.Duration(tc.offset) * time.Second)
			assertSnapshotResolution(t, fixed, tc.civil, []time.Time{want})
		})
	}
}

func TestLoadZoneFromTZDataKeepsDocumentRules(t *testing.T) {
	t.Parallel()
	data := snapshotTZif(nil, nil, []int32{-6 * 3600}, "")
	z, err := LoadZoneFromTZData("America/New_York", data)
	if err != nil {
		t.Fatal(err)
	}
	clear(data)
	local, err := ParseLocalDateTime("2026-10-14T09:00:00")
	if err != nil {
		t.Fatal(err)
	}
	dt, err := local.Resolve(z).Only()
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 10, 14, 15, 0, 0, 0, time.UTC)
	if !dt.Instant().Std().Equal(want) || z.ID() != "America/New_York" {
		t.Fatalf("document rules: %v in %q, want %v", dt, z.ID(), want)
	}
	projected, err := InstantFromStd(want).In(z)
	if err != nil || projected.Time() != local.Time() || projected.Date() != local.Date() {
		t.Fatalf("forward projection: %v, %v", projected, err)
	}
	named, err := LoadZone("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	namedDT, err := local.Resolve(named).Only()
	if err != nil || !namedDT.Instant().Std().Equal(time.Date(2026, 10, 14, 13, 0, 0, 0, time.UTC)) {
		t.Fatalf("document rules polluted named lookup: %v, %v", namedDT, err)
	}
}

func TestDocumentZoneIdentityAndEncoding(t *testing.T) {
	t.Parallel()
	load := func(id string, offset int32) Zone {
		t.Helper()
		z, err := LoadZoneFromTZData(id, snapshotTZif(nil, nil, []int32{offset}, ""))
		if err != nil {
			t.Fatal(err)
		}
		return z
	}
	z := load("America/New_York", -21600)
	other := load("America/New_York", -18000)
	same := load("America/New_York", -21600)
	if z.Equal(other) || !z.Equal(same) || z.Equal(load("Other", -21600)) {
		t.Error("Zone.Equal must compare name and exact rule source identity")
	}
	named, err := LoadZone("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	if z.Equal(named) || named.Equal(z) {
		t.Error("custom rules equal named rules")
	}
	dt, err := InstantFromStd(time.Date(2026, 10, 14, 15, 0, 0, 0, time.UTC)).In(z)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []any{z, dt} {
		if _, err := json.Marshal(value); !errors.Is(err, ErrInvalidZone) {
			t.Errorf("JSON would lose document rules: %T, %v", value, err)
		}
	}
	utc, err := dt.In(Zone{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := json.Marshal(utc); err != nil {
		t.Fatal(err)
	}
	if !utc.Instant().Equal(dt.Instant()) {
		t.Fatal("explicit UTC conversion changed instant")
	}
}

func TestLoadZoneFromTZDataHeaders(t *testing.T) {
	t.Parallel()
	const second = 44 + 6 + 4 // header, one local-time type, and "TST\x00"
	v2 := snapshotTZif(nil, nil, []int32{3600}, "")
	v1 := slices.Clone(v2[:second])
	v1[4] = 0
	v3 := slices.Clone(v2)
	v3[4], v3[second+4] = '3', '3'
	for _, data := range [][]byte{v1, v2, v3} {
		if _, err := LoadZoneFromTZData("Test/Valid", data); err != nil {
			t.Errorf("valid TZif version %q: %v", data[4], err)
		}
	}

	badMagic := slices.Clone(v2)
	badMagic[second] = 'X'
	mismatch := slices.Clone(v2)
	mismatch[second+4] = '3'
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"signature", badMagic},
		{"version", mismatch},
		{"missing", v2[:second]},
		{"truncated", v2[:second+43]},
	} {
		z, err := LoadZoneFromTZData("Test/"+tc.name, tc.data)
		if !z.IsZero() || !errors.Is(err, ErrInvalidZone) {
			t.Errorf("%s: got %v, %v, want zero zone and ErrInvalidZone", tc.name, z, err)
		}
	}
}

func TestLoadZoneFromTZDataRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	valid := snapshotTZif(nil, nil, []int32{3600}, "")
	for _, test := range []struct {
		name string
		data []byte
	}{
		{"", valid}, {" \t", valid}, {"UTC", valid}, {"utc", valid}, {"Local", valid}, {"local", valid},
		{" UTC ", valid}, {" Office ", valid}, {"+24:00", valid}, {"UTC+24", valid},
		{"Z", valid}, {"+08", valid}, {"-5", valid}, {"+0800", valid}, {"+08:00", valid},
		{"+08:00:00", valid}, {"UTC+8", valid}, {"UTC-05:00", valid},
		{"Test\nZone", valid}, {"Test\x00Zone", valid}, {"\xff", valid},
		{"Test/Zone", nil}, {"Test/Zone", []byte("invalid")},
		{"Test/Zone", append(append([]byte(nil), valid...), make([]byte, 10<<20)...)},
	} {
		z, err := LoadZoneFromTZData(test.name, test.data)
		var detail *TimeError
		if !z.IsZero() || !errors.Is(err, ErrInvalidZone) || !errors.As(err, &detail) || detail.Hint == "" {
			t.Errorf("LoadZoneFromTZData(%q, %d bytes) = %v, %v", test.name, len(test.data), z, err)
		}
	}
	for _, allowed := range []string{"+08/Custom", "+08:00-Office", "Office-East", "+08x00"} {
		z, err := LoadZoneFromTZData(allowed, valid)
		if err != nil || z.ID() != allowed {
			t.Errorf("LoadZoneFromTZData(%q) = %v, %v, want valid custom zone", allowed, z, err)
		}
	}
}

func TestDocumentZoneFutureRule(t *testing.T) {
	t.Parallel()
	future, err := LoadZoneFromTZData("Document/Future", snapshotTZif(nil, nil, []int32{-18000}, "EST5EDT,M3.2.0,M11.1.0"))
	if err != nil {
		t.Fatal(err)
	}
	assertSnapshotResolution(t, future, time.Date(2500, 7, 1, 9, 0, 0, 0, time.UTC), []time.Time{time.Date(2500, 7, 1, 13, 0, 0, 0, time.UTC)})
}
