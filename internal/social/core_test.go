package social

import (
	"path/filepath"

	"testing"
)

func TestCrashReservation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "crash.db")
	l, err := openLedger(path)
	if err != nil {
		t.Fatal(err)
	}
	id := Digest("intent")
	if _, ok := l.reserveIntent(Fingerprint{ID: id, Key: "hash"}, Uncertain(id)); !ok {
		t.Fatal("reserve")
	}
	l.Close()
	l, err = openLedger(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if r, won := l.reserveIntent(Fingerprint{ID: id, Key: "alternate"}, Uncertain(id)); won || r.State != "unknown" {
		t.Fatal(r)
	}
}
