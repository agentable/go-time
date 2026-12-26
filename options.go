package gotime

// DateOrder controls how slash dates (e.g. "04/05/2026") are ordered.
type DateOrder uint8

const (
	// DateOrderStrict infers order only when exactly one month/day interpretation
	// is a valid calendar date; otherwise reports StatusAmbiguous / ErrAmbiguousDate.
	DateOrderStrict DateOrder = iota
	// DateOrderMonthFirst interprets slash dates as MM/DD/YYYY (e.g. US).
	DateOrderMonthFirst
	// DateOrderDayFirst interprets slash dates as DD/MM/YYYY (e.g. GB/AU/EU).
	DateOrderDayFirst
)

type optionKind uint8

const (
	optionNone optionKind = iota
	optionZone
	optionDateOrder
)

// Option configures Parse, ParseDate, and ParseInterval.
// Option is an immutable value type; the zero Option is a no-op.
type Option struct {
	kind      optionKind
	zone      Zone
	dateOrder DateOrder
}

type config struct {
	zone      Zone
	zoneSet   bool
	dateOrder DateOrder
}

// WithZone sets the timezone used to resolve floating local date-time inputs.
func WithZone(zone Zone) Option {
	return Option{
		kind: optionZone,
		zone: normalizeZone(zone),
	}
}

// WithDateOrder sets how slash dates (e.g. "04/05/2026") are interpreted.
func WithDateOrder(order DateOrder) Option {
	return Option{
		kind:      optionDateOrder,
		dateOrder: order,
	}
}

func applyOptions(opts []Option) config {
	var cfg config
	for _, o := range opts {
		switch o.kind {
		case optionNone:
		case optionZone:
			cfg.zone = o.zone
			cfg.zoneSet = true
		case optionDateOrder:
			cfg.dateOrder = o.dateOrder
		}
	}
	return cfg
}
