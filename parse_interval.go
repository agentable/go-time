package gotime

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

func parseInterval(input string, cfg *config) (ParseResult, bool) {
	left, right, ok := strings.Cut(input, "/")
	if !ok {
		return ParseResult{}, false
	}

	startIsDur := looksLikeDurationOrPeriod(left)
	endIsDur := looksLikeDurationOrPeriod(right)

	if startIsDur && endIsDur {
		return invalidResult(input, ErrInvalidFormat, "interval cannot have two duration components",
			"Use ISO 8601 interval format: start/end, start/duration, or duration/end"), true
	}
	var start, end ParseResult
	var startMatched, endMatched bool
	if startIsDur {
		start, startMatched = parseIntervalDuration(input, left), true
	} else {
		start, startMatched = parseIntervalBoundary(input, left, "start", cfg)
	}
	if endIsDur {
		end, endMatched = parseIntervalDuration(input, right), true
	} else {
		end, endMatched = parseIntervalBoundary(input, right, "end", cfg)
	}
	if !startMatched && !endMatched {
		return ParseResult{}, false
	}
	if start.status == statusInvalid {
		return start, true
	}
	if end.status == statusInvalid {
		return end, true
	}

	// Fast path: 1x1 resolved endpoints require no candidate slice allocation or sorting.
	if start.status == statusResolved && end.status == statusResolved {
		iv, err := intervalFromParts(start.kind, start.payload, end.kind, end.payload, input)
		if errors.Is(err, ErrIntervalReversed) {
			return invalidResult(input, ErrIntervalReversed, "interval end is before start", "Ensure the interval end is at or after the start"), true
		}
		if err != nil {
			return intervalBuildError(input, err), true
		}
		zone := firstNonZeroZone(start.zone, end.zone)
		warnings := mergeWarnings(start.warnings, end.warnings)
		return resolvedInterval(input, iv, zone, warnings), true
	}

	// Ambiguous path: Cartesian product of endpoint candidates.
	starts := intervalPartCandidates(&start)
	ends := intervalPartCandidates(&end)
	candidates := make([]Candidate, 0, len(starts)*len(ends))
	for si := range starts {
		for ei := range ends {
			iv, err := intervalFromParts(starts[si].kind, starts[si].payload, ends[ei].kind, ends[ei].payload, input)
			if errors.Is(err, ErrIntervalReversed) {
				continue
			}
			if err != nil {
				return intervalBuildError(input, err), true
			}
			candidates = append(candidates, Candidate{
				warnings: mergeWarnings(starts[si].warnings, ends[ei].warnings),
				zone:     firstNonZeroZone(starts[si].zone, ends[ei].zone),
				payload:  parsedPayload{a: iv.start, b: iv.end},
				kind:     kindInterval,
			})
		}
	}
	slices.SortFunc(candidates, func(a, b Candidate) int {
		if order := a.payload.a.Compare(b.payload.a); order != 0 {
			return order
		}
		return a.payload.b.Compare(b.payload.b)
	})
	candidates = slices.CompactFunc(candidates, func(a, b Candidate) bool {
		return a.payload.a.Equal(b.payload.a) && a.payload.b.Equal(b.payload.b)
	})
	switch len(candidates) {
	case 0:
		return invalidResult(input, ErrIntervalReversed, "interval end is before start", "Ensure the interval end is at or after the start"), true
	case 1:
		c := candidates[0]
		return resolvedInterval(input, Interval{start: c.payload.a, end: c.payload.b}, c.zone, c.warnings), true
	default:
		return ParseResult{
			input:      input,
			warnings:   mergeWarnings(start.warnings, end.warnings),
			candidates: candidates,
			zone:       firstNonZeroZone(start.zone, end.zone),
			status:     statusAmbiguous,
			kind:       kindInterval,
			ambiguity:  ambiguityDuplicateTime,
		}, true
	}
}

func firstNonZeroZone(a, b Zone) Zone {
	if !a.IsZero() {
		return a
	}
	return b
}

func mergeWarnings(a, b []Warning) []Warning {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	if len(b) == 0 {
		return slices.Clone(a)
	}
	if len(a) == 0 {
		return slices.Clone(b)
	}
	out := make([]Warning, len(a), len(a)+len(b))
	copy(out, a)
	for _, w := range b {
		if !slices.ContainsFunc(out, func(existing Warning) bool {
			return existing.Code == w.Code && existing.Message == w.Message
		}) {
			out = append(out, w)
		}
	}
	return out
}

func intervalBuildError(input string, err error) ParseResult {
	if te, ok := errors.AsType[*TimeError](err); ok {
		copied := *te
		copied.Input = input
		return ParseResult{input: input, err: &copied, status: statusInvalid}
	}
	return invalidResult(input, ErrInvalidFormat, "cannot construct interval",
		"use absolute endpoints and a non-negative duration whose result can be represented")
}

func intervalPartCandidates(r *ParseResult) []Candidate {
	if r.status == statusAmbiguous {
		return r.candidates
	}
	return []Candidate{{
		warnings: r.warnings,
		zone:     r.zone,
		payload:  r.payload,
		kind:     r.kind,
	}}
}

func intervalFromParts(startKind kindTag, startPayload parsedPayload, endKind kindTag, endPayload parsedPayload, input string) (Interval, error) {
	startInstant, startOK := payloadInstant(startKind, startPayload)
	endInstant, endOK := payloadInstant(endKind, endPayload)
	if !startOK && startKind != kindDuration {
		return Interval{}, invalidIntervalType(input, "start", startKind.kind()).err
	}
	if !endOK && endKind != kindDuration {
		return Interval{}, invalidIntervalType(input, "end", endKind.kind()).err
	}
	if startKind == kindDuration {
		return NewIntervalEndingAt(endInstant, Duration(startPayload.a.sec))
	}
	if endKind == kindDuration {
		return NewIntervalStartingAt(startInstant, Duration(endPayload.a.sec))
	}
	return NewInterval(startInstant, endInstant)
}

func payloadInstant(k kindTag, p parsedPayload) (Instant, bool) {
	if k == kindInstant || k == kindDateTime {
		return p.a, true
	}
	return Instant{}, false
}

func parseIntervalBoundary(input, part, label string, cfg *config) (ParseResult, bool) {
	if r, ok := parseDateTimeStage(part, cfg); ok {
		return validateIntervalPart(input, label, &r), true
	}
	if r, ok := parseDateStage(part, cfg); ok {
		return validateIntervalPart(input, label, &r), true
	}
	if r, ok := parseTimeStage(part); ok {
		return validateIntervalPart(input, label, &r), true
	}
	return invalidResult(input, ErrInvalidFormat,
		fmt.Sprintf("invalid interval %s: parse failed", label),
		"Use ISO 8601 interval format"), false
}

func parseIntervalDuration(input, part string) ParseResult {
	r := parseDuration(part)
	return validateIntervalPart(input, "duration", &r)
}

func validateIntervalPart(input, label string, r *ParseResult) ParseResult {
	switch r.status {
	case statusResolved:
		if label == "duration" {
			if r.kind == kindDuration {
				if Duration(r.payload.a.sec).IsNegative() {
					return invalidResult(input, ErrInvalidDuration, "interval length must not be negative", "use a non-negative exact duration")
				}
				return *r
			}
			return invalidResult(input, ErrIncompatibleTypes,
				fmt.Sprintf("interval %s must be a duration, got %s", label, r.kind.kind()),
				"Use a PT-prefixed exact duration such as PT1H30M")
		}
		if r.kind == kindInstant || r.kind == kindDateTime {
			return *r
		}
		return invalidIntervalType(input, label, r.kind.kind())
	case statusAmbiguous:
		for i := range r.candidates {
			c := &r.candidates[i]
			if label == "duration" {
				if c.kind != kindDuration {
					return invalidIntervalType(input, label, c.kind.kind())
				}
			} else if c.kind != kindInstant && c.kind != kindDateTime {
				return invalidIntervalType(input, label, c.kind.kind())
			}
		}
		res := *r
		res.input = input
		return res
	case statusInvalid:
		if r.err != nil {
			err := *r.err
			err.Message = fmt.Sprintf("invalid interval %s: %s", label, r.err.Message)
			err.Input = input
			res := *r
			res.input = input
			res.err = &err
			return res
		}
		return invalidResult(input, ErrInvalidFormat,
			fmt.Sprintf("invalid interval %s: parse failed", label),
			"Use ISO 8601 interval format")
	default:
		return invalidResult(input, ErrInvalidFormat,
			fmt.Sprintf("invalid interval %s", label),
			"Use ISO 8601 interval format")
	}
}

func invalidIntervalType(input, label string, kind Kind) ParseResult {
	return invalidResult(input, ErrIncompatibleTypes,
		fmt.Sprintf("interval %s must resolve to instant or datetime, got %s", label, kind),
		"Use explicit datetimes with timezone information for interval boundaries")
}
