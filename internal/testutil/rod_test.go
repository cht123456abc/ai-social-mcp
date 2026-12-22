package testutil

import "testing"

func TestRodTarget(t *testing.T) {
	target := NewRodTarget(t.Context(), "https://home.example/")
	for _, u := range []string{"https://home.example/", "https://upload.example/"} {
		target.SetURL(u)
		info, err := target.Page.Context(t.Context()).Info()
		if err != nil || info.URL != u {
			t.Fatalf("Page.Info() = %+v, %v, want %s", info, err, u)
		}
	}
}
