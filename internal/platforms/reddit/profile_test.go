package reddit

import (
	"testing"
)

func TestSelfLinkAccount(t *testing.T) {
	for _, tc := range []struct {
		name, path, label, want string
	}{
		{"matching link", "/user/Example_77/", "u/Example_77", "Example_77"},
		{"different drawer account", "/user/Example_77/", "u/Other_77", ""},
		{"unverified label", "/user/Example_77/", "View Profile", ""},
		{"non-profile route", "/user/Example_77/comments/", "u/Example_77", ""},
		{"unsafe path", "/user/Example%2F77/", "u/Example/77", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := (selfLink{Path: tc.path, Label: tc.label}).account(); got != tc.want {
				t.Errorf("account() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestProfileSnapshot(t *testing.T) {
	const target = home + "user/Example_77/"
	for _, tc := range []struct {
		name     string
		snapshot profileSnapshot
		code     string
	}{
		{"profile", profileSnapshot{target, "u/Example_77", "Example", "0 followers"}, ""},
		{"singular", profileSnapshot{target, "u/Example_77", "Example", "1 follower"}, ""},
		{"formatted count", profileSnapshot{target, "u/Example_77", "Example", "1,234 followers"}, ""},
		{"another origin", profileSnapshot{"https://example.test/user/Example_77/", "u/Example_77", "Example", "0 followers"}, "account_mismatch"},
		{"another route", profileSnapshot{target + "comments/", "u/Example_77", "Example", "0 followers"}, "account_mismatch"},
		{"another owner", profileSnapshot{target, "u/Other_77", "Example", "0 followers"}, "account_mismatch"},
		{"ambiguous owner", profileSnapshot{target, "", "Example", "0 followers"}, "page_changed"},
		{"missing name", profileSnapshot{target, "u/Example_77", "", "0 followers"}, "page_changed"},
		{"missing count", profileSnapshot{target, "u/Example_77", "Example", ""}, "page_changed"},
		{"unlabeled count", profileSnapshot{target, "u/Example_77", "Example", "7"}, "page_changed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.snapshot.verify("Example_77")
			if got.Code != tc.code {
				t.Fatalf("verify() code = %q, want %q", got.Code, tc.code)
			}
			if tc.code == "" && (got.Account != "Example_77" || got.Submission != "not_sent") {
				t.Fatalf("unexpected success metadata %#v", got)
			}
		})
	}
}
