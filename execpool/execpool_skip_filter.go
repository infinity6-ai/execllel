package execpool

import (
	"fmt"
	"regexp"
	"strings"
)

// SkipFilter filters command execution by exact ID or regular expression matching.
type SkipFilter struct {
	exact   map[string]bool
	regexes []*regexp.Regexp
}

// ParseSkipFilter parses a list of filter patterns into a *SkipFilter.
// If an item begins with '/', it is parsed as a regular expression (leading and trailing '/' are trimmed).
// Otherwise, it is treated as a comma-separated list of exact command IDs.
func ParseSkipFilter(patterns ...string) (*SkipFilter, error) {
	sf := &SkipFilter{
		exact: make(map[string]bool),
	}

	for _, item := range patterns {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}

		if strings.HasPrefix(item, "/") {
			pattern := strings.TrimPrefix(item, "/")
			pattern = strings.TrimSuffix(pattern, "/")
			re, err := regexp.Compile(pattern)
			if err != nil {
				return nil, fmt.Errorf("invalid skip regex %q: %w", item, err)
			}
			sf.regexes = append(sf.regexes, re)
		} else {
			parts := strings.Split(item, ",")
			for _, p := range parts {
				p = strings.TrimSpace(p)
				if p != "" {
					sf.exact[p] = true
				}
			}
		}
	}

	return sf, nil
}

// Matches returns true if the given command ID matches any exact ID or regular expression in the filter.
func (sf *SkipFilter) Matches(id string) bool {
	if sf == nil {
		return false
	}

	if sf.exact[id] {
		return true
	}

	for _, re := range sf.regexes {
		if re.MatchString(id) {
			return true
		}
	}

	return false
}

// Empty returns true if the filter contains no exact IDs or regexes.
func (sf *SkipFilter) Empty() bool {
	return sf == nil || (len(sf.exact) == 0 && len(sf.regexes) == 0)
}
