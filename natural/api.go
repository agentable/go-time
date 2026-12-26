package natural

import (
	"errors"
	"fmt"
	"strings"
	"time"

	gotime "github.com/agentable/go-time"
)

type optionKind uint8

const (
	optionNone optionKind = iota
	optionZone
	optionReference
	optionDateOrder
)

// Option configures [Parse]. Option is an immutable value type; the zero Option
// is a no-op.
type Option struct {
	kind      optionKind
	zone      gotime.Zone
	reference gotime.Instant
	dateOrder gotime.DateOrder
}

type config struct {
	zone         gotime.Zone
	zoneSet      bool
	reference    gotime.Instant
	referenceSet bool
	dateOrder    gotime.DateOrder
	dateOrderSet bool
}

// WithZone sets the timezone used to interpret relative calendar references and
// to resolve floating local date-times.
func WithZone(zone gotime.Zone) Option {
	return Option{kind: optionZone, zone: zone}
}

// WithReference sets the reference instant for relative expressions such as
// "tomorrow" or "next Friday". Relative date and datetime expressions also
// require [WithZone].
func WithReference(ref gotime.Instant) Option {
	return Option{kind: optionReference, reference: ref}
}

// WithDateOrder overrides the slash-date ordering inferred from the locale
// (e.g. MM/DD/YYYY for en-US, DD/MM/YYYY for en-GB and en-AU).
func WithDateOrder(order gotime.DateOrder) Option {
	return Option{kind: optionDateOrder, dateOrder: order}
}

func applyOptions(opts []Option) config {
	var cfg config
	for _, o := range opts {
		switch o.kind {
		case optionNone:
		case optionZone:
			cfg.zone = o.zone
			cfg.zoneSet = true
		case optionReference:
			cfg.reference = o.reference
			cfg.referenceSet = true
		case optionDateOrder:
			cfg.dateOrder = o.dateOrder
			cfg.dateOrderSet = true
		}
	}
	return cfg
}

// SupportsLocale reports whether locale activates a supported natural grammar.
// Locale is matched case-insensitively as a BCP-47 tag (e.g. "en", "en-US",
// "zh-Hans", "zh-Hant", "ja", "ko", "ar", "hi", "fr", "de", "es", "pt", "ru").
// Chinese requires an explicit script subtag ("zh-Hans" or "zh-Hant"); bare
// "zh" returns false.
func SupportsLocale(locale string) bool {
	return lookupLocale(locale) != nil
}

// Parse parses formal ISO 8601 / RFC 3339 inputs first, then falls back to the
// controlled natural-language grammar for locale.
func Parse(input, locale string, opts ...Option) gotime.ParseResult {
	cfg := applyOptions(opts)
	return parseWithConfig(input, locale, &cfg)
}

func parseWithConfig(input, locale string, cfg *config) gotime.ParseResult {
	// Formal-first: build stack-only option slice (at most 2 options).
	var formalOptsBuf [2]gotime.Option
	formalOpts := formalOptsBuf[:0]
	if cfg.zoneSet {
		formalOpts = append(formalOpts, gotime.WithZone(cfg.zone))
	}
	if cfg.dateOrderSet {
		formalOpts = append(formalOpts, gotime.WithDateOrder(cfg.dateOrder))
	} else if order, ok := dateOrderForLocale(locale); ok {
		formalOpts = append(formalOpts, gotime.WithDateOrder(order))
	}

	formal := gotime.Parse(input, formalOpts...)
	if formal.Status() != gotime.StatusInvalid {
		return formal
	}
	trimmed := strings.TrimSpace(input)
	if trimmed == "" || !errors.Is(formal.Err(), gotime.ErrInvalidFormat) {
		return formal
	}

	spec := lookupLocale(locale)
	if spec == nil {
		return formal
	}

	var refDate time.Time
	if cfg.referenceSet && cfg.zoneSet {
		z := cfg.zone
		if z.IsZero() {
			z = gotime.UTC()
		}
		projected := cfg.reference.Std().In(z.Location())
		refDate = time.Date(projected.Year(), projected.Month(), projected.Day(), 0, 0, 0, 0, time.UTC)
	}

	res, ok := parseWithSpec(trimmed, refDate, spec)
	if !ok {
		return formal
	}
	if res.needsReference && !cfg.referenceSet {
		return gotime.NewInvalidResult(input, &gotime.TimeError{
			Code:    gotime.CodeInvalidFormat,
			Message: "natural language expression requires a reference instant",
			Input:   input,
			Hint:    "pass natural.WithReference(gotime.Now()) at the product boundary or provide a fixed reference for deterministic parsing",
			Err:     gotime.ErrInvalidFormat,
		})
	}
	if res.needsReference && !cfg.zoneSet {
		return gotime.NewInvalidResult(input, &gotime.TimeError{
			Code:    gotime.CodeInvalidZone,
			Message: "natural language expression requires a zone for its calendar reference",
			Input:   input,
			Hint:    "pass natural.WithZone with the IANA zone used to interpret the reference instant",
			Err:     gotime.ErrInvalidZone,
		})
	}
	return resultFromGrammar(input, &res, cfg)
}

func resultFromGrammar(input string, r *result, cfg *config) gotime.ParseResult {
	switch r.kind {
	case kindDate:
		d, err := gotime.NewDate(r.year, r.month, r.day)
		if err != nil {
			return gotime.NewInvalidResult(input, &gotime.TimeError{
				Code:    gotime.CodeInvalidDate,
				Message: "natural date is outside the supported civil domain",
				Input:   input,
				Hint:    "use a reference and expression whose result is between 0000-01-01 and 9999-12-31",
				Err:     gotime.ErrInvalidDate,
			})
		}
		if len(r.dateOffsets) != 0 {
			candidates := make([]gotime.Candidate, 0, len(r.dateOffsets))
			for _, offset := range r.dateOffsets {
				candDate, addErr := d.Add(gotime.Days(offset))
				if addErr != nil {
					return gotime.NewInvalidResult(input, &gotime.TimeError{
						Code:    gotime.CodeInvalidDate,
						Message: "a possible natural date is outside the supported civil domain",
						Input:   input,
						Hint:    "use an explicit date between 0000-01-01 and 9999-12-31",
						Err:     gotime.ErrInvalidDate,
					})
				}
				c, _ := gotime.NewCandidate(candDate)
				candidates = append(candidates, c)
			}
			ambig, _ := gotime.NewAmbiguousResult(input, candidates)
			return ambig
		}
		resolved, _ := gotime.NewResolvedResult(input, d)
		return resolved

	case kindDateTime:
		d, err := gotime.NewDate(r.year, r.month, r.day)
		if err != nil {
			return gotime.NewInvalidResult(input, &gotime.TimeError{
				Code:    gotime.CodeInvalidDate,
				Message: "natural datetime contains an invalid calendar date",
				Input:   input,
				Hint:    "use a reference and expression whose date is between 0000-01-01 and 9999-12-31",
				Err:     gotime.ErrInvalidDate,
			})
		}
		tm, err := gotime.NewTimeNanos(r.hour, r.minute, r.second, r.nanosecond)
		if err != nil {
			return gotime.NewInvalidResult(input, &gotime.TimeError{
				Code:    gotime.CodeInvalidTime,
				Message: "natural datetime contains an invalid clock time",
				Input:   input,
				Hint:    "provide a valid local clock time",
				Err:     gotime.ErrInvalidTime,
			})
		}
		ldt := gotime.NewLocalDateTime(d, tm)
		z := cfg.zone
		if z.IsZero() {
			z = gotime.UTC()
		}
		resolution := ldt.Resolve(z)
		assumed := gotime.Warning{
			Code:    gotime.WarnAssumedZone,
			Message: fmt.Sprintf("zone %s applied to floating input", z.ID()),
			Hint:    "include an explicit timezone or offset in the input to silence this warning",
		}
		switch resolution.Status() {
		case gotime.LocalResolved:
			dt, _ := resolution.Only()
			resolved, _ := gotime.NewResolvedResult(input, dt, assumed)
			return resolved
		case gotime.LocalNonexistent:
			_, onlyErr := resolution.Only()
			if te, ok := errors.AsType[*gotime.TimeError](onlyErr); ok {
				return gotime.NewInvalidResult(input, te)
			}
			return gotime.NewInvalidResult(input, &gotime.TimeError{
				Code:    gotime.CodeNonexistentTime,
				Message: "local time does not exist in zone",
				Input:   input,
				Hint:    "choose an existing local date and time in this zone",
				Err:     gotime.ErrNonexistentTime,
			})
		case gotime.LocalAmbiguous:
			dts := resolution.Candidates()
			candidates := make([]gotime.Candidate, 0, len(dts))
			for _, dt := range dts {
				dupWarn := gotime.Warning{
					Code:    gotime.WarnDuplicateTime,
					Message: dt.Std().Format("MST (-07:00)"),
					Hint:    "Choose this candidate when its offset matches the intended occurrence.",
				}
				c, _ := gotime.NewCandidate(dt, assumed, dupWarn)
				candidates = append(candidates, c)
			}
			ambig, _ := gotime.NewAmbiguousResult(input, candidates, assumed)
			return ambig
		default:
			return gotime.NewInvalidResult(input, &gotime.TimeError{
				Code:    gotime.CodeInvalidTime,
				Message: "cannot resolve local datetime",
				Input:   input,
				Hint:    "provide a valid local calendar date, clock time, and zone",
				Err:     gotime.ErrInvalidTime,
			})
		}

	case kindDuration:
		resolved, _ := gotime.NewResolvedResult(input, gotime.Duration(r.durNanos))
		return resolved

	case kindPeriod:
		resolved, _ := gotime.NewResolvedResult(input, gotime.Period{
			Years:  r.periodYears,
			Months: r.periodMonths,
			Days:   r.periodDays,
		})
		return resolved

	case kindInvalid:
		code, sentinel := grammarError(r.errorKind)
		if sentinel == nil {
			return gotime.NewInvalidResult(input, &gotime.TimeError{
				Code:    gotime.CodeInvalidFormat,
				Message: "natural language parser returned unexpected error",
				Input:   input,
				Hint:    "check the input syntax or use ISO 8601 format",
				Err:     gotime.ErrInvalidFormat,
			})
		}
		return gotime.NewInvalidResult(input, &gotime.TimeError{
			Code:    code,
			Message: r.errMessage,
			Input:   input,
			Hint:    r.errHint,
			Err:     sentinel,
		})

	default:
		return gotime.NewInvalidResult(input, &gotime.TimeError{
			Code:    gotime.CodeInvalidFormat,
			Message: "natural language parser returned unexpected result",
			Input:   input,
			Hint:    "check the input syntax or use ISO 8601 format",
			Err:     gotime.ErrInvalidFormat,
		})
	}
}

func grammarError(k errorKind) (gotime.ErrorCode, error) {
	switch k {
	case errorOverflow:
		return gotime.CodeOverflow, gotime.ErrOverflow
	case errorInvalidDate:
		return gotime.CodeInvalidDate, gotime.ErrInvalidDate
	case errorInvalidTime:
		return gotime.CodeInvalidTime, gotime.ErrInvalidTime
	case errorInvalidDuration:
		return gotime.CodeInvalidDuration, gotime.ErrInvalidDuration
	default:
		return "", nil
	}
}

// ParseDateTime parses a formal or natural date-time expression in locale using
// an explicit zone and reference instant.
func ParseDateTime(input, locale string, zone gotime.Zone, ref gotime.Instant) (gotime.DateTime, error) {
	r := Parse(input, locale, WithZone(zone), WithReference(ref))
	if err := typedResultError(&r, gotime.KindDateTime); err != nil {
		return gotime.DateTime{}, err
	}
	dt, _ := r.DateTime()
	return dt, nil
}

// ParseDate parses a formal or natural calendar date expression in locale using
// an explicit zone and reference instant.
func ParseDate(input, locale string, zone gotime.Zone, ref gotime.Instant) (gotime.Date, error) {
	r := Parse(input, locale, WithZone(zone), WithReference(ref))
	if err := typedResultError(&r, gotime.KindDate); err != nil {
		return gotime.Date{}, err
	}
	d, _ := r.Date()
	return d, nil
}

// ParseDuration parses a formal or natural exact-time duration expression in locale.
func ParseDuration(input, locale string) (gotime.Duration, error) {
	r := Parse(input, locale)
	if err := typedResultError(&r, gotime.KindDuration); err != nil {
		return 0, err
	}
	d, _ := r.Duration()
	return d, nil
}

// ParsePeriod parses a formal or natural calendar period expression in locale.
func ParsePeriod(input, locale string) (gotime.Period, error) {
	r := Parse(input, locale)
	if err := typedResultError(&r, gotime.KindPeriod); err != nil {
		return gotime.Period{}, err
	}
	p, _ := r.Period()
	return p, nil
}

func typedResultError(r *gotime.ParseResult, want gotime.Kind) error {
	switch r.Status() {
	case gotime.StatusResolved:
		if r.Kind() == want {
			for _, w := range r.Warnings() {
				if w.Code == gotime.WarnTruncatedPrecision {
					return &gotime.TimeError{
						Code:    gotime.CodeInvalidFormat,
						Message: "fractional seconds exceed nanosecond precision",
						Input:   r.Input(),
						Hint:    "use at most nine fractional second digits, or call Parse to inspect the truncated value",
						Err:     gotime.ErrInvalidFormat,
					}
				}
			}
			return nil
		}
		return &gotime.TimeError{
			Code:    gotime.CodeIncompatibleTypes,
			Message: "parsed value has a different kind than the typed parser expected",
			Input:   r.Input(),
			Hint:    "input parsed as " + string(r.Kind()) + "; call the matching typed parser or natural.Parse instead",
			Err:     gotime.ErrIncompatibleTypes,
		}
	case gotime.StatusAmbiguous:
		if r.Kind() == gotime.KindDateTime || r.Kind() == gotime.KindInterval {
			return &gotime.TimeError{
				Code:    gotime.CodeDuplicateTime,
				Message: "input is ambiguous; inspect Parse(...).Candidates() to choose",
				Input:   r.Input(),
				Hint:    "call natural.Parse to inspect candidates and choose the intended offset",
				Err:     gotime.ErrDuplicateTime,
			}
		}
		return &gotime.TimeError{
			Code:    gotime.CodeAmbiguousDate,
			Message: "input is ambiguous; inspect Parse(...).Candidates() to choose",
			Input:   r.Input(),
			Hint:    "call natural.Parse to inspect candidates or pass an explicit date",
			Err:     gotime.ErrAmbiguousDate,
		}
	case gotime.StatusInvalid:
		if err := r.Err(); err != nil {
			return err
		}
		return &gotime.TimeError{
			Code:    gotime.CodeInvalidFormat,
			Message: "parse failed",
			Input:   r.Input(),
			Hint:    "check the input syntax and locale",
			Err:     gotime.ErrInvalidFormat,
		}
	default:
		return &gotime.TimeError{
			Code:    gotime.CodeInvalidFormat,
			Message: "parse returned unknown status",
			Input:   r.Input(),
			Hint:    "call natural.Parse to inspect Status",
			Err:     gotime.ErrInvalidFormat,
		}
	}
}

// dateOrderForLocale returns the documented slash-date order for en-US, en-GB,
// and en-AU (with optional Latn script and -u- Unicode extensions).
func dateOrderForLocale(locale string) (gotime.DateOrder, bool) {
	if locale == "" {
		return gotime.DateOrderStrict, false
	}
	sub, rest := nextSubtag(locale)
	if !asciiEqualFold(sub, "en") || rest == "" {
		return gotime.DateOrderStrict, false
	}
	sub, rest = nextSubtag(rest)
	if len(sub) == 4 {
		if !asciiEqualFold(sub, "latn") || rest == "" {
			return gotime.DateOrderStrict, false
		}
		sub, rest = nextSubtag(rest)
	}
	if len(sub) != 2 {
		return gotime.DateOrderStrict, false
	}
	var order gotime.DateOrder
	switch {
	case asciiEqualFold(sub, "us"):
		order = gotime.DateOrderMonthFirst
	case asciiEqualFold(sub, "gb"), asciiEqualFold(sub, "au"):
		order = gotime.DateOrderDayFirst
	default:
		return gotime.DateOrderStrict, false
	}
	// Reject variants and non-'u' extensions; allow -u-... Unicode extensions.
	if rest != "" {
		sub, rest = nextSubtag(rest)
		if len(sub) == 1 && (sub[0] == 'u' || sub[0] == 'U') && rest != "" {
			return order, true
		}
		return gotime.DateOrderStrict, false
	}
	return order, true
}

func nextSubtag(s string) (sub, rest string) {
	if i := strings.IndexByte(s, '-'); i >= 0 {
		return s[:i], s[i+1:]
	}
	return s, ""
}

func asciiEqualFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range len(a) {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
