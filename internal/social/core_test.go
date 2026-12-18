package social

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestCrashReservation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "crash.db")
	l, err := openLedger(path)
	if err != nil {
		t.Fatal(err)
	}
	id := Digest("intent")
	if _, ok := l.reserveOperation(id, "hash", "guard", Uncertain(id)); !ok {
		t.Fatal("reserve")
	}
	l.Close()
	l, err = openLedger(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if r, won := l.reserveOperation(id, "alternate", "guard", Uncertain(id)); won || r.State != "unknown" {
		t.Fatal(r)
	}
}

func TestFilterCapabilities(t *testing.T) {
	all := Capabilities()
	signedOut := FilterCapabilities(all, false, false)
	wantSignedOut := []string{
		"browser_act", "browser_cdp", "browser_close", "browser_open", "browser_screenshot", "browser_snapshot", "browser_wait",
		"check_login_status", "get_login_qrcode", "release_session",
	}
	if !slices.Equal(signedOut, wantSignedOut) {
		t.Fatalf("signedOut=%v want=%v", signedOut, wantSignedOut)
	}
	readOnly := FilterCapabilities(all, true, false)
	for _, op := range readOnly {
		if (Command{Op: op}).Mutation() {
			t.Fatalf("readOnly unexpectedly included mutation %s", op)
		}
	}
	if len(readOnly) != 17 {
		t.Fatalf("expected 17 non-mutation capabilities, got %d: %v", len(readOnly), readOnly)
	}
	full := FilterCapabilities(all, true, true)
	if !slices.Equal(full, all) {
		t.Fatalf("full=%v want=%v", full, all)
	}
}
