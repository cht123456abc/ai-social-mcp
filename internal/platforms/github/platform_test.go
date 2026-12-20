package github

import "testing"

func TestValidateRepository(t *testing.T) {
	for _, in := range []repositoryInput{{"Octo-Cat", ".github"}, {"golang", "go"}} {
		if err := validateRepository(in); err != nil {
			t.Errorf("rejected valid input %+v: %v", in, err)
		}
	}
	for _, in := range []repositoryInput{{"", "go"}, {"golang", ""}, {"u@github.com", "r"}, {"u", "a/b"}, {"u", ".."}, {"u", "a%2fb"}, {"u", "a?b"}} {
		if err := validateRepository(in); err == nil {
			t.Errorf("accepted invalid input %+v", in)
		}
	}
}

func TestVerifiedSummary(t *testing.T) {
	in := repositoryInput{Owner: "octocat", Repo: "demo"}
	fixture := repositoryPage{
		URL:          "https://github.com/octocat/demo",
		Loaded:       true,
		Names:        []string{"Octocat/Demo"},
		Visibility:   []string{"true"},
		Canonicals:   []string{"https://github.com/Octocat/Demo"},
		Descriptions: []string{"A public demonstration."},
	}
	want := repositorySummary{FullName: "Octocat/Demo", Description: "A public demonstration."}
	if got, err := verifiedSummary(in, fixture); got != want || err != nil {
		t.Fatalf("got %+v, %v, want %+v", got, err, want)
	}
	tests := []struct {
		name   string
		change func(*repositoryPage)
	}{
		{"still loading", func(p *repositoryPage) { p.Loaded = false }},
		{"lookalike domain", func(p *repositoryPage) { p.URL = "https://github.com.example/octocat/demo" }},
		{"unexpected scheme", func(p *repositoryPage) { p.URL = "http://github.com/octocat/demo" }},
		{"unexpected port", func(p *repositoryPage) { p.URL = "https://github.com:444/octocat/demo" }},
		{"renamed or redirected repository", func(p *repositoryPage) { p.URL = "https://github.com/octocat/demo2" }},
		{"repository subpage", func(p *repositoryPage) { p.URL += "/issues" }},
		{"percent-encoded alternate path", func(p *repositoryPage) { p.URL = "https://github.com/%6fctocat/demo" }},
		{"mismatched repository metadata", func(p *repositoryPage) { p.Names = []string{"other/Demo"} }},
		{"duplicate repository names", func(p *repositoryPage) { p.Names = []string{"Octocat/Demo", "Octocat/Demo"} }},
		{"private repository", func(p *repositoryPage) { p.Visibility = []string{"false"} }},
		{"ambiguous visibility", func(p *repositoryPage) { p.Visibility = []string{"true", "false"} }},
		{"mismatched canonical URL", func(p *repositoryPage) { p.Canonicals = []string{"https://github.com/Octocat/Demo2"} }},
		{"duplicate canonical URLs", func(p *repositoryPage) { p.Canonicals = []string{p.URL, p.URL} }},
		{"no description node", func(p *repositoryPage) { p.Descriptions = nil }},
		{"blank description", func(p *repositoryPage) { p.Descriptions = []string{" \n\t"} }},
		{"duplicate descriptions", func(p *repositoryPage) { p.Descriptions = []string{"One", "Two"} }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			page := fixture
			tc.change(&page)
			if got, err := verifiedSummary(in, page); got != (repositorySummary{}) || err == nil {
				t.Errorf("accepted invalid page: %+v, %v", got, err)
			}
		})
	}
}

func TestRejectLookalikeName(t *testing.T) {
	in := repositoryInput{Owner: "octocat", Repo: "kit"}
	page := repositoryPage{
		URL: "https://github.com/octocat/kit", Loaded: true,
		Names: []string{"octocat/Kit"}, Visibility: []string{"true"},
		Canonicals: []string{"https://github.com/octocat/kit"}, Descriptions: []string{"A description."},
	}
	if got, err := verifiedSummary(in, page); got != (repositorySummary{}) || err == nil {
		t.Fatalf("accepted lookalike repository name: %+v, %v", got, err)
	}
}
