# Domain model

## Value and wire identity

Each time value in the table has a valid zero value. Arithmetic returns new
values and leaves its inputs unchanged. See [API surface](70-api-surface.md)
for construction and [computation](40-computation.md) for arithmetic.

| Value | Representation & authority | Wire codec |
| --- | --- | --- |
| `Instant` | 16 B pointer-free UTC timeline point (seconds since `0001-01-01T00:00:00Z` + nanoseconds). Runtime range follows `time.Time`, with separate checked epoch projections. | `TextAppender` / `TextMarshaler` / `TextUnmarshaler` (UTC RFC 3339Nano string) |
| `DateTime` | 24 B pair of `Instant` + immutable `Zone`. `Instant` determines ordering and equality. `Zone` determines local `Date()` and `Time()`. | JSON v2 object with `instant` and `zone` |
| `LocalDateTime` | 12 B pointer-free civil `Date` + `Time` awaiting resolution against a `Zone`. | Text codec (`"YYYY-MM-DDTHH:MM:SS[.fraction]"`) |
| `Date` | 4 B pointer-free Gregorian calendar day in years `0000..9999`. Every `Date` value is valid; all calendar queries (`Weekday`, `YearDay`, `ISOWeek`, `DaysInMonth`, `IsLeapYear`, `DaysUntil`) are total and error-free. | Text codec (`"YYYY-MM-DD"`) |
| `Time` | 8 B pointer-free local clock reading with nanosecond precision. | Text codec (`"HH:MM:SS[.fraction]"`) |
| `Duration` | 8 B signed `int64` exact elapsed nanoseconds. `String()` emits canonical ISO 8601 (`"PT1H30M"`, `"PT0S"`). | Text codec (ISO 8601 clock duration string) |
| `Period` | 12 B calendar offset with signed `int32` `Years`, `Months`, `Days`. Overall direction requires a reference date. | Text codec (`"P1Y3M7D"`, `"P+1Y-2M+3D"`, `"P0D"`) |
| `Interval` | 32 B pointer-free half-open UTC range `[start, end)`. Zero-length `[t, t)` is valid. | JSON v2 object with `start` and `end` |
| `Zone` | 8 B handle to an immutable named or explicit TZif rule snapshot. | Text codec (named IANA ID, e.g. `"Asia/Tokyo"`) |

## Zero values

| Value | Meaning and behavior |
| --- | --- |
| `Instant{}`, `DateTime{}` | `0001-01-01T00:00:00Z` (matching Go's `time.Time{}`). `DateTime.IsZero` reports both instant and zone zero. |
| `Date{}` | Valid `0001-01-01`, matching `Instant{}`, `DateTime{}`, and `time.Time{}`. Encodes as `"0001-01-01"`. |
| `Time{}` | Valid midnight, encodes as `"00:00:00"`. |
| `LocalDateTime{}` | Valid `0001-01-01T00:00:00`, encodes as `"0001-01-01T00:00:00"`. |
| `Duration(0)` | Zero elapsed time, encodes as `"PT0S"`. |
| `Period{}` | No calendar shift, encodes as `"P0D"`. |
| `Interval{}` | Empty range `[0001-01-01T00:00:00Z, 0001-01-01T00:00:00Z)`. |
| `Zone{}` | UTC value semantics across `ID`, `String`, `Equal`, `Location`, and text/JSON encoding (`"UTC"`). `IsZero` reports the zero representation. |
| `LocalResolution{}` | Unresolved state (`Status() == ""`). `Only`, `Earliest`, and `Latest` return `ErrInvalidTime`. |

## Wire invariants

- **Scalar text codecs**: `Instant`, `Date`, `Time`, `LocalDateTime`,
  `Duration`, `Period`, and `Zone` implement `encoding.TextAppender`,
  `encoding.TextMarshaler`, and `encoding.TextUnmarshaler`. This gives
  first-class support across `encoding/json/v2`, `encoding/json`, JSON map
  keys, `flag.TextVar`, and `log/slog`.
- **Instant & Interval endpoints**: Accept
  `YYYY-MM-DDTHH:MM:SS[.fraction](Z|±HH:MM)` with fixed widths, uppercase `T`/`Z`,
  decimal-point fractions of 1..9 digits, offset bounds `00..23`/`00..59`, and
  normalized UTC year `0000..9999`. Marshal emits canonical UTC `Z` with
  trailing fractional zeros trimmed. Invalid calendar dates return
  `ErrInvalidDate`; invalid clocks return `ErrInvalidTime`; UTC years outside
  `0000..9999` return `ErrOverflow`.
- **DateTime & Interval objects**: Implement streaming `json.MarshalerTo` and
  `json.UnmarshalerFrom` as closed JSON objects. `DateTime` requires the
  canonical UTC spelling of `instant` and a named IANA `zone`. Decoding
  projects the instant with the reader's [bundled rules](50-timezone.md#zone-identity-and-sources).
  The object stores no rule version or offset.
  Custom TZif zones cannot be serialized by name and return `ErrInvalidZone`.

## Decoding a value or a document

If `UnmarshalText` or `UnmarshalJSONFrom` returns an error, its receiver stays
unchanged. In `encoding/json/v2`, `null` resets the value to zero. The outer
`json.Unmarshal` can still reject trailing data after the receiver has accepted
the first value. For example, `null {}` can clear a `DateTime` or `Interval`
before the decoder reports the extra object.

To keep the previous value until the entire document is valid, decode into a
temporary variable.

```go
var next gotime.DateTime
if err := json.Unmarshal(data, &next); err != nil {
    return err
}
current = next
```

For a stream, call `json.UnmarshalDecode` once per value. See the
[document and stream examples](../wire_reload_test.go).

## Zone keys

`(Zone{}).Equal(UTC())` is true, yet Go treats them as distinct map keys.
Both encode as `"UTC"`. Decoding that key yields the named `UTC()` zone.
Encoding a map that contains both keys returns `jsontext.ErrDuplicateName`
under the default JSON v2 options. Custom TZif keys return `ErrInvalidZone`.

Normalize zero zones on insertion and lookup. Choose how to handle a
duplicate when combining maps.

```go
func key(z gotime.Zone) gotime.Zone {
    if z.IsZero() {
        return gotime.UTC()
    }
    return z
}
```
