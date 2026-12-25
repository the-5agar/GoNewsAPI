package newsapi

import (
	"net/url"
	"strconv"
	"strings"
	"time"
)

// timeLayout is the ISO 8601 format in which the API accepts the from and to
// parameters. Times are converted to UTC before formatting.
const timeLayout = "2006-01-02T15:04:05"

func setString[E ~string](v url.Values, key string, value E) {
	if value != "" {
		v.Set(key, string(value))
	}
}

func setInt(v url.Values, key string, value int) {
	if value != 0 {
		v.Set(key, strconv.Itoa(value))
	}
}

// setCSV joins values with commas, skipping empty ones, as the API expects
// for list parameters such as sources or domains.
func setCSV[E ~string](v url.Values, key string, values []E) {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			parts = append(parts, string(value))
		}
	}
	if len(parts) > 0 {
		v.Set(key, strings.Join(parts, ","))
	}
}

func setTime(v url.Values, key string, value time.Time) {
	if !value.IsZero() {
		v.Set(key, value.UTC().Format(timeLayout))
	}
}
