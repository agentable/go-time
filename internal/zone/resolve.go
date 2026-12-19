package zone

// ResolveLocation resolves an IANA name, ASCII case-insensitive IANA name, or
// Windows timezone name into a canonical ID and rule snapshot.
func ResolveLocation(id string) (string, *Rules, bool) {
	if id == "" || id == "Local" {
		return "", nil, false
	}

	if loc, err := Load(id); err == nil {
		return id, loc, true
	}

	if canonical, ok := findCanonicalCase(id); ok {
		if loc, err := Load(canonical); err == nil {
			return canonical, loc, true
		}
	}

	if iana, ok := WindowsToIANA[id]; ok {
		if loc, err := Load(iana); err == nil {
			return iana, loc, true
		}
	}

	return "", nil, false
}

func findCanonicalCase(id string) (string, bool) {
	lower, ok := asciiLower(id)
	if !ok {
		return "", false
	}
	idx, err := bundledIndex()
	if err != nil {
		return "", false
	}
	canonical, ok := idx.folded[lower]
	return canonical, ok
}
