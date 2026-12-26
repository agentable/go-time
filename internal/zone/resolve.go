package zone

import "sync"

var windowsFolded = sync.OnceValue(func() map[string]string {
	m := make(map[string]string, len(WindowsToIANA))
	for name, iana := range WindowsToIANA {
		if lower, ok := asciiLower(name); ok {
			m[lower] = iana
		}
	}
	return m
})

// ResolveLocation resolves an IANA name, ASCII case-insensitive IANA name, or
// ASCII case-insensitive Windows timezone name into a canonical ID and rule
// snapshot without allocating discarded errors on fallback paths.
func ResolveLocation(id string) (string, *Rules, bool) {
	if id == "" || id == "Local" {
		return "", nil, false
	}
	if id == "UTC" {
		return "UTC", UTCRules, true
	}

	idx, err := bundledIndex()
	if err != nil {
		return "", nil, false
	}

	if _, ok := idx.files[id]; ok {
		if rules, err := Load(id); err == nil {
			return id, rules, true
		}
		return "", nil, false
	}

	lower, ok := asciiLower(id)
	if !ok {
		return "", nil, false
	}
	if lower == "utc" {
		return "UTC", UTCRules, true
	}
	if canonical, ok := idx.folded[lower]; ok {
		if rules, err := Load(canonical); err == nil {
			return canonical, rules, true
		}
		return "", nil, false
	}
	if iana, ok := windowsFolded()[lower]; ok {
		if rules, err := Load(iana); err == nil {
			return iana, rules, true
		}
	}
	return "", nil, false
}
