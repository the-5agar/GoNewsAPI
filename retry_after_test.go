package newsapi

import (
	"net/http"
	"testing"
	"time"
)

func TestParseRetryAfter(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 25, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		value string
		want  time.Duration
		ok    bool
	}{
		{value: "", ok: false},
		{value: "not a duration", ok: false},
		{value: "0", want: 0, ok: true},
		{value: "30", want: 30 * time.Second, ok: true},
		{value: "-5", want: 0, ok: true},
		{value: "9223372037", want: time.Duration(1<<63 - 1), ok: true},
		{value: "99999999999999999999", want: time.Duration(1<<63 - 1), ok: true},
		{value: "-99999999999999999999", want: 0, ok: true},
		{value: "99999999999999999999x", ok: false},
		{value: now.Add(90 * time.Second).Format(http.TimeFormat), want: 90 * time.Second, ok: true},
		{value: now.Add(-time.Hour).Format(http.TimeFormat), want: 0, ok: true},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			t.Parallel()

			got, ok := parseRetryAfter(tt.value, now)
			if ok != tt.ok {
				t.Fatalf("parseRetryAfter(%q) ok = %t, want %t", tt.value, ok, tt.ok)
			}
			if got != tt.want {
				t.Errorf("parseRetryAfter(%q) = %s, want %s", tt.value, got, tt.want)
			}
		})
	}
}
