package xiaohongshu

import "testing"

func TestOwnerAndDisplayCount(t *testing.T) {
	s := profileSnapshot{LoginID: "test", URL: home + "user/profile/test", LoginRedID: "public", Basic: userBasicInfo{Nickname: "same", RedID: "public"}, Interactions: []userInteraction{{Type: "fans", Name: "粉丝", Count: "1.2万+"}}}
	if v, r := s.verify("test"); r.Code != "" || v != "1.2万+" {
		t.Fatal(v, r)
	}
	for _, change := range []func(*profileSnapshot){
		func(v *profileSnapshot) { v.LoginID = "switched" },
		func(v *profileSnapshot) { v.PageID = "different" },
		func(v *profileSnapshot) { v.OwnerID = "different" },
		func(v *profileSnapshot) { v.Basic.RedID = "different" },
		func(v *profileSnapshot) { v.Basic.RedID = "" },
		func(v *profileSnapshot) { v.URL = home + "user/profile/other" },
		func(v *profileSnapshot) { v.Basic.Nickname = "" },
		func(v *profileSnapshot) { v.Guest = true },
		func(v *profileSnapshot) { v.Interactions = nil },
		func(v *profileSnapshot) {
			v.Interactions = []userInteraction{{Type: "fans", Name: "粉丝", Count: "--"}}
		},
	} {
		bad := s
		change(&bad)
		if _, r := bad.verify("test"); r.Code == "" {
			t.Fatal(bad)
		}
	}
}
