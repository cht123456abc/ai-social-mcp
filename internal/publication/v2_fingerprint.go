package publication

import (
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"slices"
	"strings"
)

// Field order, casing and zero values are part of the v2 ledger format.
func Fingerprint(v social.View, in Post) social.Fingerprint {
	op, other := "publish_with_video", "publish_content"
	if len(in.Images) > 0 {
		op, other = other, op
	}
	id := func(p Post) string {
		var x struct {
			Platform string `json:"platform"`
			Account  string `json:"account"`
			Action   string `json:"action"`
			Confirm  bool   `json:"confirm"`

			Images     []string `json:"images,omitempty"`
			Visibility string   `json:"visibility,omitempty"`
			Original   bool     `json:"is_original,omitempty"`
			AI         bool     `json:"is_ai_generated,omitempty"`
			Browser    struct{}
			Media      struct {
				Platform string   `json:"platform"`
				Account  string   `json:"account"`
				Video    string   `json:"video,omitempty"`
				Title    string   `json:"title"`
				Content  string   `json:"content,omitempty"`
				Tags     []string `json:"tags,omitempty"`
				Key      string   `json:"key"`
			}

			Filters                      struct{}
			Op, Feed, User, Tab, Keyword string
			Days, Limit                  int
			Headed                       bool
		}
		x.Platform, x.Account, x.Confirm, x.Op = v.Platform, v.Account, true, op
		x.Images, x.Visibility, x.Original, x.AI = p.Images, p.Visibility, p.Original, p.AI
		x.Media.Platform, x.Media.Account = v.Platform, v.Account
		x.Media.Title, x.Media.Content, x.Media.Video, x.Media.Tags = p.Title, p.Content, p.Video, p.Tags
		return social.Digest([]string{"platform", social.Digest(x)})
	}
	f := social.Fingerprint{ID: id(in), Key: social.Digest([]string{"platform", v.Platform, v.Account, op, v.Key}), Action: op}
	f.OtherKeys = []string{social.Digest([]string{"platform", v.Platform, v.Account, other, v.Key})}
	texts := []string{in.Content}
	lf := strings.ReplaceAll(strings.ReplaceAll(in.Content, "\r\n", "\n"), "\r", "\n")
	if strings.Contains(lf, "\n") {
		for _, sep := range []string{"\n", "\r", "\r\n"} {
			if t := strings.ReplaceAll(lf, "\n", sep); t != in.Content {
				texts = append(texts, t)
			}
		}
	}
	tags := [][]string{in.Tags}
	if len(in.Tags) > 0 {
		bare, pref := slices.Clone(in.Tags), slices.Clone(in.Tags)
		for i, t := range in.Tags {
			bare[i] = strings.TrimSpace(strings.TrimLeft(t, "#"))
			pref[i] = "#" + bare[i]
		}
		tags = append(tags, bare, pref)
	}
	audiences := []string{in.Visibility}
	if in.Visibility == "" || in.Visibility == "公开可见" {
		audiences = []string{"", "公开可见"}
	}
	for _, body := range texts {
		for _, set := range tags {
			for _, vis := range audiences {
				p := in
				p.Content, p.Tags, p.Visibility = body, set, vis
				if alt := id(p); alt != f.ID && !slices.Contains(f.Equivalent, alt) {
					f.Equivalent = append(f.Equivalent, alt)
				}
			}
		}
	}
	return f
}
