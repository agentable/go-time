package gotime

import "time"

// Now returns the current moment as an Instant (UTC, no monotonic reading).
func Now() Instant { return InstantFromStd(time.Now()) }

// NowIn returns the current moment projected into zone z as a DateTime.
func NowIn(z Zone) DateTime { return dateTimeFromTimeTrusted(time.Now(), z) }

// TodayIn returns the current calendar date in z. A zero Zone selects UTC.
// To use the host's zone, pass its explicitly loaded IANA zone.
func TodayIn(z Zone) Date { return dateFromTimeTrusted(time.Now().In(z.Location())) }
