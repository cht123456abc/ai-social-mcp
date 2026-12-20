package github

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

const home = "https://github.com/"

func Platform() social.Platform {
	return social.Platform{Name: "github", Home: home, Capabilities: []social.Capability{
		social.Read("repository.summary", "公开仓库的完整名称和 About 简介。", social.Public, validateRepository, summary),
		social.Read("repository.topics", "指定公开仓库可见的 Topics 标签，未加载或无标签时不返回空列表。", social.Public, validateRepository, topics),
	}}
}

type repositoryInput struct {
	Owner string `json:"owner" jsonschema:"仓库所有者用户名或组织名"`
	Repo  string `json:"repo" jsonschema:"仓库名"`
}

var ownerName = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?$`)
var repoName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

func validateRepository(in repositoryInput) error {
	if !ownerName.MatchString(in.Owner) || !repoName.MatchString(in.Repo) || in.Repo == "." || in.Repo == ".." {
		return errors.New("invalid GitHub owner or repository")
	}
	return nil
}

type repositoryPage struct {
	Groups       [][]topic `json:"groups"`
	URL          string    `json:"url"`
	Loaded       bool      `json:"loaded"`
	Names        []string  `json:"names"`
	Visibility   []string  `json:"visibility"`
	Canonicals   []string  `json:"canonicals"`
	Descriptions []string  `json:"descriptions"`
}

type repositorySummary struct {
	FullName    string
	Description string
}

const readRepository = `withTopics => {
	if (location.origin !== 'https://github.com' || document.readyState === 'loading') {
		return {url: location.href, loaded: false};
	}
	const meta = (selector) => Array.from(document.head.querySelectorAll(selector), (node) => node.content);
	const visible = node=>node.checkVisibility({visibilityProperty:true,opacityProperty:true});
 const groups = withTopics ? Array.from(document.querySelectorAll('react-app[app-name="code-view"] [data-component="TopicTag.Group"]')).filter(visible).map(g=>
  Array.from(g.querySelectorAll('[data-component="TopicTag"]'),a=>({label:visible(a)?a.innerText.trim():'',url:a.href}))
 ) : [];
 const descriptions = withTopics ? [] : Array.from(document.querySelectorAll(
		'react-app[app-name="code-view"] [class^="sidebarSection__"] > p[class^="description__"][data-component="Text"]'
	)).filter((node) => node.checkVisibility({visibilityProperty: true})).map((node) => node.textContent.trim());
	return {
		url: location.href,
		loaded: true,
 groups,
		names: meta('meta[name="octolytics-dimension-repository_nwo"]'),
		visibility: meta('meta[name="octolytics-dimension-repository_public"]'),
		canonicals: meta('meta[property="og:url"]'),
		descriptions
	};
}`

func loadRepository(ctx context.Context, v social.View, in repositoryInput, withTopics bool) (repositoryPage, error) {
	var snapshot repositoryPage
	page := v.Page.Context(ctx)
	if err := page.Navigate(home + in.Owner + "/" + in.Repo); err != nil {
		return snapshot, err
	}
	if err := page.WaitLoad(); err != nil {
		return snapshot, err
	}
	value, err := page.Eval(readRepository, withTopics)
	if err != nil {
		return snapshot, err
	}

	if err := value.Value.Unmarshal(&snapshot); err != nil {
		return snapshot, err
	}
	return snapshot, nil
}

func summary(ctx context.Context, v social.View, in repositoryInput) social.Result {
	snapshot, err := loadRepository(ctx, v, in, false)
	if err != nil {
		return social.PageError()
	}
	out, err := verifiedSummary(in, snapshot)
	if err != nil {
		return social.Fail("page_unavailable", "read", "未核实指定公开仓库及其唯一的 About 简介，请检查仓库地址和公开状态。")
	}
	return social.DataResult(v.Account, map[string]any{"full_name": out.FullName, "description": out.Description})
}

func matchesRepository(rawURL, fullName string) bool {
	u, err := url.Parse(rawURL)
	return err == nil && u.Scheme == "https" && u.Host == "github.com" && u.User == nil &&
		u.RawQuery == "" && !u.ForceQuery && !strings.Contains(rawURL, "#") &&
		strings.EqualFold(u.EscapedPath(), "/"+fullName)
}

func checkRepository(in repositoryInput, page repositoryPage) error {
	requested := in.Owner + "/" + in.Repo
	if !page.Loaded || !matchesRepository(page.URL, requested) ||
		len(page.Names) != 1 ||
		len(page.Visibility) != 1 || page.Visibility[0] != "true" ||
		len(page.Canonicals) != 1 || !matchesRepository(page.Canonicals[0], requested) {
		return errors.New("unverified GitHub repository summary")
	}
	owner, repo, _ := strings.Cut(page.Names[0], "/")
	if validateRepository(repositoryInput{Owner: owner, Repo: repo}) != nil || !strings.EqualFold(page.Names[0], requested) {
		return errors.New("unverified GitHub repository name")
	}
	return nil
}
func verifiedSummary(in repositoryInput, page repositoryPage) (repositorySummary, error) {
	if checkRepository(in, page) != nil || len(page.Descriptions) != 1 || !social.Valid(page.Descriptions[0], 2048) {
		return repositorySummary{}, errors.New("unverified description")
	}
	return repositorySummary{FullName: page.Names[0], Description: page.Descriptions[0]}, nil
}
