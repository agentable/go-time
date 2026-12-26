# Time zones

## Overview

`go-time` uses named, immutable TZif rule snapshots paired with stdlib
`*time.Location` for projection. Named lookup and text/JSON encoding use IANA
identities; explicit TZif loading supports document-owned rules. Numeric
offsets are input syntax for `Instant`, never zone identities; abbreviations are
display metadata owned by stdlib `time.Time.Zone`.

## Zone API

```go
func UTC() Zone
func LoadZone(id string) (Zone, error)
func LoadZoneFromTZData(id string, data []byte) (Zone, error)
func MustLoadZone(id string) Zone
func ResolveZone(id string) (Zone, error)
func Zones() []string
func ZoneCatalogVersion() string
```

- `UTC()` returns the immutable UTC `Zone` (function rather than mutable package variable).
- `LoadZone` accepts exact canonical names and links from the bundled runtime
  archive (plus `"UTC"`). Each archive entry caches one immutable snapshot
  on first use. Concurrent lookups of the same name share that work. Warm
  loads need no lock or allocation. `"Local"` and empty strings are rejected
  with `ErrInvalidZone`.
- `MustLoadZone` is the sole panicking constructor, intended only for fixed
  source-code constants.
- `ResolveZone` accepts exact or ASCII case-insensitive IANA names/links and
  ASCII case-insensitive CLDR Windows timezone names (territory `001`),
  restoring official spelling before strict loading. It never resolves
  abbreviations or fixed numeric offsets (the six CLDR Windows names `UTC+12`,
  `UTC+13`, `UTC-02`, `UTC-08`, `UTC-09`, `UTC-11` map to IANA `Etc/GMT*`).
- `Zones()` returns a sorted, cloned copy of the generated IANA catalog.
  `ZoneCatalogVersion()` returns the IANA tzdb version locked in
  `internal/zone/sources.json` (kept in lockstep with bundled `zoneinfo.zip`).

## Explicit rule data

`LoadZoneFromTZData(id, data)` loads an isolated, uncached snapshot from
caller-supplied TZif bytes (bounded to 10 MiB). It accepts single-block v1
data and v2 or v3 data with matching TZif signatures and version bytes in
both headers. A missing or mismatched second header returns `ErrInvalidZone`.
Loading the data never registers `id` for named lookup or reads host files.

`id` must be nonblank valid UTF-8 with no leading/trailing whitespace or
control characters, and cannot be `UTC`, `Local` (case-insensitive), or a
numeric offset label (`Z`, `±H`, `±HH`, `±HHMM`, `±H:MM`, `±HH:MM`, `±H:MM:SS`,
`±HH:MM:SS`, or `UTC±...`). Because a name alone cannot reconstruct custom
rules, `Zone.AppendText`/`MarshalText` and `DateTime.MarshalJSONTo` reject
custom zones with `ErrInvalidZone`.

## Zone identity and sources

`Zone` is an 8-byte handle (`*ianazone.Rules`). The zero `Zone{}` has UTC value
semantics across `ID()` (`"UTC"`), `String()`, `Equal(UTC())`, `Location()`
(`time.UTC`), and text encoding (`"UTC"`). `IsZero()` reports the zero
representation.

`Zone.Equal` compares pointer equality first, then identifier, source kind
(named vs custom), and SHA-256 of the exact TZif bytes.

`LoadZone`, `ResolveZone` and named-zone decoders use the same bundled
`zoneinfo.zip` archive. They ignore `ZONEINFO` and system zone files so
the same build projects an instant consistently across machines. For
standard-library conversions, reuse `zone.Location()`. Calling
`time.LoadLocation(zone.ID())` separately may select different rules.

Adopt new rules by rebuilding and deploying with an updated archive.
`ZoneCatalogVersion()` identifies the bundled tzdb release. A stored name
carries no version, so a later build can project an instant differently.
Applications that require exact replay should keep the instant, identifier
and original TZif bytes together and use `LoadZoneFromTZData` both when
creating the value and when reading it back.

## Generator provenance

`internal/zone/gen` is the single generator for `internal/zone/catalog.go`
(IANA `zone.tab`), `internal/zone/windows.go` (CLDR `windowsZones.xml`), and
lock verification. `internal/zone/sources.json` locks versions, commit-pinned
URLs, and SHA-256 digests, and tests enforce `iana.version == zoneinfo.version`.

## DST resolution

`LocalDateTime.Resolve(z)` classifies civil wall-clock times explicitly without
hiding gaps or folds:

- `LocalResolved`: unique occurrence (`Only()`, `Earliest()`, `Latest()` all return it).
- `LocalNonexistent`: DST spring-forward gap or skipped calendar day (`Only()`, `Earliest()`, `Latest()` return `ErrNonexistentTime`).
- `LocalAmbiguous`: DST fall-back overlap with 2+ chronological occurrences (`Only()` returns `ErrDuplicateTime`; `Earliest()` returns the first; `Latest()` returns the last; `Candidates()` returns a cloned slice).

`LocalResolution` stores up to two candidates inline for zero-allocation
resolution on normal times and standard DST folds, spilling only on rare 3+
overlaps.

Internally, `internal/zone` uses an O(1) `ZoneBounds` fast path guarded by a
verified TZif safe window (`lastTxSec - 366 days`, avoiding Go stdlib's
post-transition POSIX `tzset` edge bugs), falling back to an exhaustive
reverse-offset scan over every offset present in the TZif local types and POSIX
footer. Both paths preserve exact nanoseconds and are verified against each
other across all 598 bundled zones.

## Forbidden

- Do not use numeric offsets as canonical zone identity.
- Do not expose display offsets, abbreviations, DST booleans, or transition
  enumerators on `Zone` (call `instant.Std().In(zone.Location()).Zone()`).
- Do not introduce `LocalZone`, `GuessZone`, or mutable package-global zone vars.
