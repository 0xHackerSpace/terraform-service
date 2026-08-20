package domain

import (
	"fmt"
	"strconv"
	"strings"
)

// LatestVersionConstraint is the symbolic version accepted where a concrete
// release is not required, such as a workspace pinned to the newest Terraform.
const LatestVersionConstraint = "latest"

// version is a parsed major.minor.patch triple, used to validate and order
// releases without pulling in a semantic-versioning dependency.
//
// Pre-release and build metadata (1.2.3-beta.1, 1.2.3+build) are deliberately
// not supported: ordering them correctly is real work, and nothing in the
// current scope publishes one. Accepting them would need a parser change here
// and nowhere else.
type version struct {
	major, minor, patch int
}

// parseVersion accepts "1.2.3" or "v1.2.3" and reports whether it is a
// well-formed release.
func parseVersion(raw string) (version, bool) {
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "v")

	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return version{}, false
	}

	numbers := make([]int, 0, 3)
	for _, part := range parts {
		// strconv.Atoi accepts a leading sign; a version component must not.
		if part == "" || strings.ContainsAny(part, "+-") {
			return version{}, false
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return version{}, false
		}
		numbers = append(numbers, n)
	}
	return version{major: numbers[0], minor: numbers[1], patch: numbers[2]}, true
}

// less reports whether v precedes other. Only an ordering predicate is needed
// — versions are sorted, never three-way compared — so a full comparator would
// carry a branch nothing can reach.
func (v version) less(other version) bool {
	if v.major != other.major {
		return v.major < other.major
	}
	if v.minor != other.minor {
		return v.minor < other.minor
	}
	return v.patch < other.patch
}

func (v version) String() string {
	return fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch)
}

// validateVersion checks a concrete release and returns it normalised, without
// any "v" prefix.
func validateVersion(field, raw string) (string, error) {
	parsed, ok := parseVersion(raw)
	if !ok {
		return "", newValidationError(field, "must be a release of the form major.minor.patch")
	}
	return parsed.String(), nil
}
