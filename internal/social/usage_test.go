package social

import (
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestBusinessWindow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.sqlite")
	now := time.Now().UTC().Truncate(time.Second)
	const name = "channel.summary"
	record := func(platform, business, key string, daysAgo, want int) {
		t.Helper()
		l, err := openLedger(path)
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		got, err := l.completeBusiness(platform, business, key, now.AddDate(0, 0, -daysAgo))
		if err != nil || got != want {
			t.Fatalf("got %d, %v, want %d", got, err, want)
		}
	}
	record("demo", name, "expired", 55, 1)
	record("demo", name, "one", 27, 2)
	record("demo", name, "one", 27, 0)
	record("demo", name, "two", 25, 2)
	record("demo:work", name, "24", 24, 1)
	record("demo", "sample.list", "24", 24, 1)
	record("demo", name, "22", 22, 3)
	record("demo", name, "21", 21, 0)
	record("demo", name, "20", 20, 0)
	record("demo", name, "-8", -8, 3)
}

func TestConcurrentBusinessPrompt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.sqlite")
	results := make(chan int, 6)
	for i := range cap(results) {
		l, err := openLedger(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		go func() {
			count, err := l.completeBusiness("demo", "sample.list", strconv.Itoa(i), time.Now())
			if err != nil {
				t.Error(err)
			}
			results <- count
		}()
	}
	prompts := 0
	for range cap(results) {
		if <-results >= 3 {
			prompts++
		}
	}
	if prompts != 1 {
		t.Fatalf("got %d prompts", prompts)
	}
}

func TestDeclineExtendsSilence(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "usage.sqlite"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	record := func(days int, want int) {
		t.Helper()
		count, err := s.store.completeBusiness("demo", "demo.edit", strconv.Itoa(days), now.Add(time.Duration(days)*24*time.Hour))
		if err != nil || count != want {
			t.Fatalf("day %d: got %d, %v, want %d", days, count, err, want)
		}
	}
	record(-12, 1)
	record(-11, 2)
	record(-10, 3)
	if r := s.DeclineSuggestion("demo", "demo.edit"); r.Code != "" {
		t.Fatal(r)
	}
	record(21, 0)
	record(22, 0)
	record(23, 0)
	record(31, 4)
}
