package social

import (
	"path/filepath"

	"testing"
)

func TestTaskSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "crash.db")
	l, err := openLedger(path)
	if err != nil {
		t.Fatal(err)
	}
	id := Digest("intent")
	if !l.createTask(Uncertain(id)) {
		t.Fatal("create task")
	}
	l.Close()
	l, err = openLedger(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if r := l.status(id); r.ID != id || r.State != "unknown" {
		t.Fatal(r)
	}
}
