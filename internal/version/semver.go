package version

import (
	"fmt"
	"strconv"
	"strings"
)

type Ver struct {
	Major int
	Minor int
	Patch int
}

func Parse(raw string) (Ver, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return Ver{}, fmt.Errorf("invalid semver: %s", raw)
	}
	maj, err := strconv.Atoi(parts[0])
	if err != nil {
		return Ver{}, fmt.Errorf("invalid major: %w", err)
	}
	min, err := strconv.Atoi(parts[1])
	if err != nil {
		return Ver{}, fmt.Errorf("invalid minor: %w", err)
	}
	pat, err := strconv.Atoi(parts[2])
	if err != nil {
		return Ver{}, fmt.Errorf("invalid patch: %w", err)
	}
	return Ver{Major: maj, Minor: min, Patch: pat}, nil
}

func Compare(a, b Ver) int {
	if a.Major != b.Major {
		if a.Major < b.Major {
			return -1
		}
		return 1
	}
	if a.Minor != b.Minor {
		if a.Minor < b.Minor {
			return -1
		}
		return 1
	}
	if a.Patch < b.Patch {
		return -1
	}
	if a.Patch > b.Patch {
		return 1
	}
	return 0
}

func Satisfies(version string, constraint string) (bool, error) {
	c := strings.TrimSpace(constraint)
	if c == "" || c == "*" {
		return true, nil
	}

	v, err := Parse(version)
	if err != nil {
		return false, err
	}

	tokens := strings.Split(c, ",")
	for _, token := range tokens {
		ok, err := evalOne(v, strings.TrimSpace(token))
		if err != nil {
			return false, err
		}
		if !ok {
			return false, nil
		}
	}
	return true, nil
}

func evalOne(v Ver, token string) (bool, error) {
	if token == "" {
		return true, nil
	}

	switch {
	case strings.HasPrefix(token, ">="):
		other, err := Parse(strings.TrimSpace(strings.TrimPrefix(token, ">=")))
		if err != nil {
			return false, err
		}
		return Compare(v, other) >= 0, nil
	case strings.HasPrefix(token, "<="):
		other, err := Parse(strings.TrimSpace(strings.TrimPrefix(token, "<=")))
		if err != nil {
			return false, err
		}
		return Compare(v, other) <= 0, nil
	case strings.HasPrefix(token, ">"):
		other, err := Parse(strings.TrimSpace(strings.TrimPrefix(token, ">")))
		if err != nil {
			return false, err
		}
		return Compare(v, other) > 0, nil
	case strings.HasPrefix(token, "<"):
		other, err := Parse(strings.TrimSpace(strings.TrimPrefix(token, "<")))
		if err != nil {
			return false, err
		}
		return Compare(v, other) < 0, nil
	case strings.HasPrefix(token, "="):
		other, err := Parse(strings.TrimSpace(strings.TrimPrefix(token, "=")))
		if err != nil {
			return false, err
		}
		return Compare(v, other) == 0, nil
	case strings.HasPrefix(token, "^"):
		base, err := Parse(strings.TrimSpace(strings.TrimPrefix(token, "^")))
		if err != nil {
			return false, err
		}
		upper := Ver{Major: base.Major + 1}
		return Compare(v, base) >= 0 && Compare(v, upper) < 0, nil
	default:
		other, err := Parse(token)
		if err != nil {
			return false, err
		}
		return Compare(v, other) == 0, nil
	}
}
