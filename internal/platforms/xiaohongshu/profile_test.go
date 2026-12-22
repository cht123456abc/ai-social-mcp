package xiaohongshu

import "testing"

func TestProfileOwner(t *testing.T) {
	s := profileSnapshot{LoginID: "test", URL: home + "user/profile/test", LoginRedID: "public"}
	s.ProfileRedID = "public"
	if r := s.verifyOwner("test"); r.Code != "" {
		t.Fatal(r)
	}
	for _, change := range []func(*profileSnapshot){
		func(v *profileSnapshot) { v.LoginID = "switched" },
		func(v *profileSnapshot) { v.PageID = "different" },
		func(v *profileSnapshot) { v.OwnerID = "different" },
		func(v *profileSnapshot) { v.ProfileRedID = "different" },
		func(v *profileSnapshot) { v.ProfileRedID = "" },
		func(v *profileSnapshot) { v.URL = home + "user/profile/other" },
		func(v *profileSnapshot) { v.Guest = true },
	} {
		bad := s
		change(&bad)
		if r := bad.verifyOwner("test"); r.Code == "" {
			t.Fatal(bad)
		}
	}
}
