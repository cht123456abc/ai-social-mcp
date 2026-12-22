package creator

import (
	"testing"
	"time"
)

func TestParsePublishedTimeAndTZ(t *testing.T) {
	t.Setenv("AI_SOCIAL_TZ", "UTC")
	if got, err := ParsePublishedTime("2026-12-18 10:15", nil); err != nil || !got.Equal(time.Date(2026, 12, 18, 10, 15, 0, 0, time.UTC)) {
		t.Fatalf("UTC parse failed: %v %v", got, err)
	}
	// Explicit RFC3339 offset overrides AI_SOCIAL_TZ.
	if got, err := ParsePublishedTime("2026-12-18T18:15:00+08:00", nil); err != nil || !got.Equal(time.Date(2026, 12, 18, 10, 15, 0, 0, time.UTC)) {
		t.Fatalf("RFC3339 parse failed: %v %v", got, err)
	}
	// Fixed numeric offset spec works without tzdata.
	t.Setenv("AI_SOCIAL_TZ", "+09:00")
	if got, err := ParsePublishedTime("2026/12/18 19:15:30", nil); err != nil || !got.Equal(time.Date(2026, 12, 18, 10, 15, 30, 0, time.UTC)) {
		t.Fatalf("offset parse failed: %v %v", got, err)
	}
	// English dashboard format works as well.
	if got, err := ParsePublishedTime("Dec 18, 2026 7:15 PM", nil); err != nil || !got.Equal(time.Date(2026, 12, 18, 10, 15, 0, 0, time.UTC)) {
		t.Fatalf("english format parse failed: %v %v", got, err)
	}
	// Unset AI_SOCIAL_TZ falls back to CST (+08:00).
	t.Setenv("AI_SOCIAL_TZ", "")
	if got, err := ParsePublishedTime("2026年12月18日 18:15", nil); err != nil || !got.Equal(time.Date(2026, 12, 18, 10, 15, 0, 0, time.UTC)) {
		t.Fatalf("default CST parse failed: %v %v", got, err)
	}

}
