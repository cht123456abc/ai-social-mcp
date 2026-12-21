package social_test

import (
	"context"
	"os"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

// Run also against unmodified 59ee35a. Interchange producer and consumer
// builds, spellings and caller keys while sharing the latest SQLite file.
type frozenImage struct{ *baselineDriver }

func (d frozenImage) Perform(context.Context, social.Command) social.Result {
	d.writes++
	return social.Uncertain("")
}

func TestImageSpellingV2(t *testing.T) {
	db, d, c := publicImageFixture(t)
	spelling(&c)
	s, err := social.New(db, map[string]social.Session{c.Platform: frozenImage{d}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	checkSpelling(t, s.Invoke(t.Context(), c), d)
}

func spelling(c *social.Command) {
	c.Media.Tags = []string{"topic"}
	c.Media.Content = "line\nnext"
	switch os.Getenv("AI_SOCIAL_SPELLING") {
	case "prefix":
		c.Media.Tags[0] = "#topic"
	case "crlf":
		c.Media.Content = "line\r\nnext"
	case "cr":
		c.Media.Content = "line\rnext"
	case "combined":
		c.Media.Content = "line\r\nnext"
		c.Media.Tags[0] = "#topic"
		c.Visibility = "公开可见"
	}
	if os.Getenv("AI_SOCIAL_SEED") == "1" {
		c.Key = "origin"
		c.Media.Key = c.Key
	}
}
func checkSpelling(t *testing.T, r social.Result, d *baselineDriver) {
	t.Helper()
	seed := os.Getenv("AI_SOCIAL_SEED") == "1"
	if r.Submission != "unknown" || r.ID == "" || seed == r.Reused || seed && d.writes != 1 || !seed && d.writes != 0 {
		t.Fatal(r, d.writes)
	}
}
