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
	if start.status == StatusInvalid {
		return start, true
	}
	if end.status == StatusInvalid {
		return end, true
	}

	var candidates []ParseResult
	starts, ends := intervalPartCandidates(start), intervalPartCandidates(end)
	for si := range starts {
		for ei := range ends {
			iv, err := intervalFromParts(&starts[si], &ends[ei])
			if errors.Is(err, ErrIntervalReversed) {
				continue
			}
			if err != nil {
				return intervalBuildError(input, err), true
			}
			candidate := intervalResult(input, cfg, &starts[si], &ends[ei])
			candidate.interval = iv
			candidates = append(candidates, candidate)
		}
	}
	slices.SortFunc(candidates, func(a, b ParseResult) int {
		if order := a.interval.start.Compare(b.interval.start); order != 0 {
			return order
		}
		return a.interval.end.Compare(b.interval.end)
	})
	candidates = slices.CompactFunc(candidates, func(a, b ParseResult) bool {
		return a.interval.Equal(b.interval)
	})
	switch len(candidates) {
	case 0:
		return invalidResult(input, ErrIntervalReversed, "interval end is before start", "Ensure the interval end is at or after the start"), true
	case 1:
		return candidates[0], true
	default:
		r := intervalResult(input, cfg, &start, &end)
		r.status = StatusAmbiguous
		r.Candidates = candidates
		r.ambiguity = ambiguityDuplicateTime
		return r, true
	}
}

func intervalBuildError(input string, err error) ParseResult {
	if te, ok := errors.AsType[*TimeError](err); ok {
		copied := *te
		copied.Input = input
		return ParseResult{status: StatusInvalid, Input: input, Error: &copied}
	}
	return invalidResult(input, ErrInvalidFormat, "cannot construct interval",
		"use absolute endpoints and a non-negative duration whose result can be represented")
}

func intervalPartCandidates(r ParseResult) []ParseResult {
	if r.status == StatusAmbiguous {
		return r.Candidates
	}
	return []ParseResult{r}
}

func intervalFromParts(start, end *ParseResult) (Interval, error) {
	startInstant, startOK := toInstant(start)
	endInstant, endOK := toInstant(end)
	if !startOK && start.kind != KindDuration {
		return Interval{}, invalidIntervalType(start.Input, "start", start.kind).Error
	}
	if !endOK && end.kind != KindDuration {
		return Interval{}, invalidIntervalType(end.Input, "end", end.kind).Error
	}
	if start.kind == KindDuration {
		return NewIntervalEndingAt(endInstant, start.duration)
	}
	if end.kind == KindDuration {
		return NewIntervalStartingAt(startInstant, end.duration)
	}
	return NewInterval(startInstant, endInstant)
}

func parseIntervalBoundary(input, part, label string, cfg *config) (ParseResult, bool) {
	if r, ok := parseDateTimeStage(part, cfg); ok {
		return validateIntervalPart(input, label, &r), true
	}
	if r, ok := parseDateStage(part, cfg); ok {
		return validateIntervalPart(input, label, &r), true
	}
	if r, ok := parseTimeStage(part, cfg); ok {
		return validateIntervalPart(input, label, &r), true
	}
	return invalidResult(input, ErrInvalidFormat,
		fmt.Sprintf("invalid interval %s: parse failed", label),
		"Use ISO 8601 interval format"), false
}

func parseIntervalDuration(input, part string) ParseResult {
	var cfg config
	r := parseDuration(part, &cfg)
	return validateIntervalPart(input, "duration", &r)
}

func validateIntervalPart(input, label string, r *ParseResult) ParseResult {
	switch r.status {
	case StatusResolved:
		if label == "duration" {
			if r.kind == KindDuration {
				if r.duration.IsNegative() {
					return invalidResult(input, ErrInvalidDuration, "interval length must not be negative", "use a non-negative exact duration")
				}
				return *r
			}
			return invalidResult(input, ErrIncompatibleTypes,
				fmt.Sprintf("interval %s must be a duration, got %s", label, r.kind),
				"Use a PT-prefixed exact duration such as PT1H30M")
		}
		if r.kind == KindInstant || r.kind == KindDateTime {
			return *r
		}
		return invalidIntervalType(input, label, r.kind)
	case StatusAmbiguous:
		for i := range r.Candidates {
			candidate := &r.Candidates[i]
			if candidate.status != StatusResolved {
				return invalidIntervalType(input, label, candidate.kind)
			}
			if checked := validateIntervalPart(input, label, candidate); checked.status != StatusResolved {
				return checked
			}
		}
		res := *r
		res.Input = input
		return res
	case StatusInvalid:
		if r.Error != nil {
			err := *r.Error
			err.Message = fmt.Sprintf("invalid interval %s: %s", label, r.Error.Message)
			err.Input = input
			res := *r
			res.Input = input
			res.Error = &err
			return res
		}
		return invalidResult(input, ErrInvalidFormat,
			fmt.Sprintf("invalid interval %s: parse failed", label),
			"Use ISO 8601 interval format")
	default:
		return invalidResult(input, ErrUnparseable,
			fmt.Sprintf("invalid interval %s", label),
			"Use ISO 8601 interval format")
	}
}

func invalidIntervalType(input, label string, kind Kind) ParseResult {
	return invalidResult(input, ErrIncompatibleTypes,
		fmt.Sprintf("interval %s must resolve to instant or datetime, got %s", label, kind),
		"Use explicit datetimes with timezone information for interval boundaries")
}

func toInstant(r *ParseResult) (Instant, bool) {
	switch r.kind {
	case KindInstant:
		return r.instant, true
	case KindDateTime:
		return r.dateTime.Instant(), true
	default:
		return Instant{}, false
	}
}

func intervalResult(input string, cfg *config, start, end *ParseResult) ParseResult {
	r := resolvedResult(input, KindInterval, cfg)
	if !start.Zone.IsZero() {
		r.Zone = start.Zone
	} else if !end.Zone.IsZero() {
		r.Zone = end.Zone
	}
	r.HasZone = start.HasZone || end.HasZone
	for _, part := range []*ParseResult{start, end} {
		for _, warning := range part.Warnings {
			if !slices.ContainsFunc(r.Warnings, func(existing Warning) bool {
				return existing.Code == warning.Code && existing.Message == warning.Message
			}) {
				r.Warnings = append(r.Warnings, warning)
			}
		}
	}
	return r
}
