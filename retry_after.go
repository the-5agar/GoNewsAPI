package newsapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// parseRetryAfter parses the value of a Retry-After header, which is either a
// number of seconds or an HTTP date. It reports false if the value is absent
// or malformed.
func parseRetryAfter(value string, now time.Time) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	const maxDelay = time.Duration(1<<63 - 1)
	seconds, err := strconv.ParseInt(value, 10, 64)
	digits := strings.TrimPrefix(strings.TrimPrefix(value, "+"), "-")
	if err == nil || (errors.Is(err, strconv.ErrRange) && strings.Trim(digits, "0123456789") == "") {
		if seconds > int64(maxDelay/time.Second) {
			return maxDelay, true
		}
		return time.Duration(max(seconds, 0)) * time.Second, true
	}
	if at, err := http.ParseTime(value); err == nil {
		return max(at.Sub(now), 0), true
	}
	return 0, false
}
