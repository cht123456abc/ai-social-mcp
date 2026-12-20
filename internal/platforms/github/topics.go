package github

import (
	"context"
	"regexp"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

type topic struct{ Label, URL string }

var topicName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,49}$`)

func verifiedTopics(in repositoryInput, page repositoryPage) []string {
	if checkRepository(in, page) != nil || len(page.Groups) != 1 {
		return nil
	}
	seen := map[string]bool{}
	var labels []string
	for _, item := range page.Groups[0] {
		if !topicName.MatchString(item.Label) || seen[item.Label] || item.URL != home+"topics/"+item.Label {
			return nil
		}
		seen[item.Label] = true
		labels = append(labels, item.Label)
	}
	return labels
}

func topics(ctx context.Context, v social.View, in repositoryInput) social.Result {
	page, err := loadRepository(ctx, v, in, true)
	if err != nil {
		return social.PageError()
	}
	labels := verifiedTopics(in, page)
	if len(labels) == 0 {
		return social.Fail("page_unavailable", "topics", "未核实公开仓库或唯一的主题标签区，请检查页面。")
	}
	return social.DataResult(v.Account, map[string]any{"full_name": page.Names[0], "topics": labels})
}
