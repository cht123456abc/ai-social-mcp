package creator

import (
	"errors"
	"strings"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

// Only platforms with a video editor opt in to publishing and read-only review.
type VideoSession struct{ *Session }

type VideoPost struct {
	Title      string `json:"title"`
	Content    string `json:"content,omitempty"`
	Video      string `json:"video"`
	Visibility string `json:"visibility"`
}

func (s Site) ValidatePost(in VideoPost) error {
	video, options := NormalizePost(in)
	if !validVideo(social.Command{Media: video, Options: options}, s.Private) {
		return errors.New("invalid video or visibility")
	}
	return nil
}

func NormalizePost(in VideoPost) (social.Video, social.Options) {
	return social.Video{Title: in.Title, Content: in.Content, Video: in.Video}, social.Options{Visibility: in.Visibility}
}

func EquivalentPosts(c social.Command) []social.Command {
	c.Media.Content = strings.ReplaceAll(strings.ReplaceAll(c.Media.Content, "\r\n", "\n"), "\r", "\n")
	return []social.Command{c}
}
