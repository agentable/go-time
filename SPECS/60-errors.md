# Errors

## Two-track model

`go-time` pairs 13 orthogonal sentinel errors (`errors.Is`) with a structured
`*TimeError` (`errors.As` / `errors.AsType[*TimeError]`):

| Sentinel | `ErrorCode` | Meaning |
| --- | --- | --- |
| `ErrInvalidFormat` | `CodeInvalidFormat` (`"INVALID_FORMAT"`) | Empty, unparseable, or syntactically invalid input |
| `ErrInvalidDate` | `CodeInvalidDate` (`"INVALID_DATE"`) | Nonexistent calendar date or incomplete date |
| `ErrInvalidTime` | `CodeInvalidTime` (`"INVALID_TIME"`) | Invalid clock time or unresolved `LocalResolution` |
| `ErrInvalidDuration` | `CodeInvalidDuration` (`"INVALID_DURATION"`) | Invalid duration syntax, excess duration precision, or negative interval length |
| `ErrInvalidPeriod` | `CodeInvalidPeriod` (`"INVALID_PERIOD"`) | Invalid period syntax, mixed sign layers, or fractional calendar unit |
| `ErrInvalidZone` | `CodeInvalidZone` (`"INVALID_ZONE"`) | Unknown/reserved zone ID, invalid offset, invalid TZif, or custom zone encode |
| `ErrAmbiguousDate` | `CodeAmbiguousDate` (`"AMBIGUOUS_DATE"`) | Multiple plausible date interpretations |
| `ErrNonexistentTime` | `CodeNonexistentTime` (`"NONEXISTENT_LOCAL_TIME"`) | Local time falls in a DST gap or skipped day |
| `ErrDuplicateTime` | `CodeDuplicateTime` (`"DUPLICATE_LOCAL_TIME"`) | Local time occurs multiple times in a DST fold |
| `ErrIntervalReversed` | `CodeIntervalReversed` (`"INTERVAL_END_BEFORE_START"`) | Interval `end < start` |
| `ErrIntervalsDisjoint` | `CodeIntervalsDisjoint` (`"INTERVALS_DISJOINT"`) | `Interval.Union` on intervals separated by a gap |
| `ErrOverflow` | `CodeOverflow` (`"OVERFLOW"`) | Arithmetic, civil year (`0000..9999`), or scalar epoch overflow |
| `ErrIncompatibleTypes` | `CodeIncompatibleTypes` (`"INCOMPATIBLE_TYPES"`) | Typed parser or interval boundary received a different concrete kind |

## TimeError contract

```go
type TimeError struct {
    Code    ErrorCode `json:"code"`
    Message string    `json:"message,omitzero"`
    Input   string    `json:"input,omitzero"`
    Hint    string    `json:"hint,omitzero"`
    Err     error     `json:"-"`
}
```

- **Safe, descriptive `Error()`**: Returns `<sentinel>: <Message>` when
  `Message` is non-empty, `<sentinel>` when `Message` is empty, `"<nil>"` on a
  nil receiver, and `"time error"` for an unknown `Code`.
- **Untrusted input isolation**. Package-created `*TimeError` values keep raw
  input out of `Message`, `Hint` and `Error()`. Treat `TimeError.Input` and
  unwrapped causes as untrusted. For invalid date or clock components in
  an RFC 3339 timestamp, the underlying `*time.ParseError` retains the parsed
  text, including fractional seconds and the original offset. Extended syntax
  gets the domain error alone.
- **Actionable hints**: Every package-created `*TimeError` carries a non-empty
  `Hint`.
- **Unwrap chain**: `Unwrap()` returns the sentinel and any real underlying
  cause (`*time.ParseError`, `ErrOverflow`, loader error) without synthetic
  private duplicate sentinels. `Code` is wire/log metadata and does not drive
  `errors.Is`.
- **JSON**: `TimeError` JSON is diagnostic output (`code`, `message`, `input`,
  `hint`); `Err` is omitted (`json:"-"`).

## Codec error semantics

- **Malformed JSON**: `encoding/json/v2` returns `*jsontext.SyntacticError` directly.
- **Wrong JSON token on scalar `TextUnmarshaler` types**: `encoding/json/v2`
  returns `*json.SemanticError` directly without calling `UnmarshalText`.
- **Empty string or invalid semantic value**: `UnmarshalText` /
  `UnmarshalJSONFrom` returns `*TimeError` with the domain sentinel
  (`ErrInvalidFormat`, `ErrInvalidDate`, `ErrInvalidTime`, `ErrInvalidDuration`,
  `ErrInvalidPeriod`, `ErrInvalidZone`, `ErrIntervalReversed`, `ErrOverflow`).
  `Duration` and `Period` range overflows retain both their outer category
  (`ErrInvalidDuration` / `ErrInvalidPeriod`) and `ErrOverflow`.
- **UTC year overflow** during timestamp decoding leaves the original timestamp
  in `TimeError.Input`, including the offset. This applies to `Instant` text
  and JSON, either `Interval` endpoint and the `instant` field of `DateTime`.
  Encoding an out-of-range `Instant` reports the computed UTC year, such as
  `year=10000`.
- If a type's decoder returns an error, it leaves its receiver unchanged.
  For errors detected later by `json.Unmarshal`, see
  [decoding a value or a document](10-domain-model.md#decoding-a-value-or-a-document).

## Panics

Only `MustLoadZone` may panic. Every other exported function and method is
total or returns an error / `ParseResult`.
