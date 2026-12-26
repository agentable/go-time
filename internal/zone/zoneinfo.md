# Bundled runtime rules

`zoneinfo.zip` is copied byte-for-byte from Go 1.27.0's
`lib/time/zoneinfo.zip`. Its `lib/time/update.bash` declares IANA tzcode/tzdata
2026c. Source: https://github.com/golang/go/blob/go1.27.0/lib/time/zoneinfo.zip

SHA-256: `b2d18a7c8fa8142097a48c99609fb3c92db5ee98bc740294e57eab8ae9f94779`

The IANA timezone database is public-domain data (see
https://www.iana.org/time-zones). This archive contains TZif rules, not display
locale data. It replaces the opaque `time/tzdata` fallback so the resolver and
stdlib Location can consume the exact same bytes.

For an intentional update, obtain the archive from a reviewed Go release,
verify its checksum, and update both `sources.json` (`zoneinfo`) and this
provenance file alongside the archive. Run `go test -race ./internal/zone .`
and `task verify`; the provenance and bundled corpus tests verify the checksum
and load every entry for forward/inverse projection. No build-time or runtime
download occurs.

The archive supplies both the accepted names (including IANA links) and their
rules. Each name lazily initializes a single immutable snapshot. This keeps
named lookup independent of `ZONEINFO`, system data and the Go installation.
Update and redeploy the archive to change the rules. Use `LoadZoneFromTZData`
to supply an isolated snapshot explicitly.

The generated identifier catalog and this archive share the tzdb version
locked in `sources.json`. `ZoneCatalogVersion()` reports that version.
Caller-supplied data has its own provenance.
