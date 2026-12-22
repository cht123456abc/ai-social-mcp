package creator

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

var defaultCST = time.FixedZone("CST", 8*3600)

// DefaultLocation resolves the operator's default timezone for parsing platform
// timestamps without explicit offsets. Controlled by AI_SOCIAL_TZ (IANA name,
// "Local", "UTC", or "+08:00"/"-05:00" offset); defaults to CST (+08:00) for
// backward compatibility with Chinese creator centers.
func DefaultLocation() *time.Location {
	return ResolveLocation(os.Getenv("AI_SOCIAL_TZ"))
}

// ResolveLocation parses a timezone spec into a *time.Location, falling back to
// CST (+08:00) when spec is empty or unrecognized.
func ResolveLocation(spec string) *time.Location {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return defaultCST
	}
	if strings.EqualFold(spec, "local") {
		return time.Local
	}
	if strings.EqualFold(spec, "utc") {
		return time.UTC
	}
	if loc, err := parseFixedOffset(spec); err == nil {
		return loc
	}
	if loc, err := time.LoadLocation(spec); err == nil {
		return loc
	}
	return defaultCST
}

func parseFixedOffset(spec string) (*time.Location, error) {
	s := spec
	if strings.HasPrefix(strings.ToUpper(s), "UTC") {
		s = s[3:]
	}
	if len(s) < 2 || (s[0] != '+' && s[0] != '-') {
		return nil, errors.New("not an offset")
	}
	sign := 1
	if s[0] == '-' {
		sign = -1
	}
	rest := s[1:]
	var hours, mins int
	var err error
	if hStr, mStr, ok := strings.Cut(rest, ":"); ok {
		hours, err = strconv.Atoi(hStr)
		if err != nil {
			return nil, err
		}
		mins, err = strconv.Atoi(mStr)
		if err != nil {
			return nil, err
		}
	} else {
		hours, err = strconv.Atoi(rest)
		if err != nil {
			return nil, err
		}
	}
	if hours < 0 || hours > 14 || mins < 0 || mins >= 60 {
		return nil, errors.New("offset out of range")
	}
	return time.FixedZone(spec, sign*(hours*3600+mins*60)), nil
}

var offsetPublishedLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02 15:04:05Z07:00",
	"2006-01-02 15:04:05 -0700",
	"2006-01-02 15:04Z07:00",
	"2006-01-02 15:04 -0700",
}

var localPublishedLayouts = []string{
	"2006年1月2日 15:04:05",
	"2006年1月2日 15:04",
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"2006/01/02 15:04:05",
	"2006/01/02 15:04",
	"2006-01-02T15:04:05",
	"2006-01-02T15:04",
	"Jan 2, 2006 15:04:05",
	"Jan 2, 2006 15:04",
	"Jan 2, 2006 3:04 PM",
}

// ParsePublishedTime parses a publication timestamp from creator dashboards or
// verification inputs. Strings carrying an explicit timezone offset (such as
// RFC3339) honor that offset; offset-free strings use loc (or DefaultLocation).
func ParsePublishedTime(raw string, loc *time.Location) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, errors.New("empty published time")
	}
	for _, layout := range offsetPublishedLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	if loc == nil {
		loc = DefaultLocation()
	}
	var lastErr error
	for _, layout := range localPublishedLayouts {
		t, err := time.ParseInLocation(layout, s, loc)
		if err == nil {
			return t, nil
		}
		lastErr = err
	}
	return time.Time{}, lastErr
}
