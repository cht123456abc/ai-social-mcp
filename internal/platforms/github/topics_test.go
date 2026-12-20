package github

import "testing"

func TestTopicsWithoutDescription(t *testing.T) {
	in := repositoryInput{"org", "demo"}
	url := home + "org/demo"
	tag := topic{"go", home + "topics/go"}
	p := repositoryPage{URL: url, Loaded: true, Names: []string{"org/demo"}, Visibility: []string{"true"}, Canonicals: []string{url}, Groups: [][]topic{{tag}}}
	if got := verifiedTopics(in, p); len(got) != 1 || got[0] != "go" {
		t.Fatal(got)
	}
	if got := verifiedTopics(repositoryInput{"other", "demo"}, p); len(got) > 0 {
		t.Fatal(got)
	}
	for _, groups := range [][][]topic{nil, {{}}, {{tag}, {tag}}, {{tag, tag}}, {{tag, {"bad", tag.URL}}}, {{{"go", "https://example.org/topics/go"}}}} {
		p.Groups = groups
		if got := verifiedTopics(in, p); len(got) > 0 {
			t.Fatal(groups, got)
		}
	}
}
