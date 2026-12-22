package social_test

import (
	"os"
	"testing"
)

// Use the same content with a different representation and caller key.
func TestImageSpellingCandidate(t *testing.T) {
	s, p, in := publicImageFixture(t)
	in.Key = "rollback"
	in.Args["tags"] = []any{"topic"}
	in.Args["content"] = "line\nnext"
	seed := os.Getenv("AI_SOCIAL_SEED") == "1"
	if seed {
		in.Key = "origin"
	}
	r := s.Run(t.Context(), in)
	if r.Submission != "unknown" || r.ID == "" || seed == r.Reused || seed && p.clicks != 1 || !seed && p.clicks != 0 {
		t.Fatal(r, p.clicks)
	}
}
