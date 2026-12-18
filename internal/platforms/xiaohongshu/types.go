package xiaohongshu

import (
	"encoding/json"
	"errors"
)

var (
	errVerificationRequired = errors.New("verification required")
	errLoginRequired        = errors.New("login required")
	errStatsPermRequired    = errors.New("creator stats permission required")
	errStatsPermPending     = errors.New("creator stats permission pending")
	errNoFeeds              = errors.New("no feeds in page state")
	errNoFeedDetail         = errors.New("no feed detail in page state")
)

type currentUserInfo struct {
	Nickname string `json:"nickname"`
	UserID   string `json:"userId"`
}

type feed struct {
	XsecToken string   `json:"xsecToken"`
	ID        string   `json:"id"`
	ModelType string   `json:"modelType"`
	NoteCard  noteCard `json:"noteCard"`
}

const modelTypeNote = "note"

func onlyNotes(feeds []feed) []feed {
	notes := make([]feed, 0, len(feeds))
	for _, f := range feeds {
		if f.ModelType == modelTypeNote {
			notes = append(notes, f)
		}
	}
	return notes
}

type noteCard struct {
	Type         string  `json:"type"`
	DisplayTitle string  `json:"displayTitle"`
	User         xhsUser `json:"user"`
}

type xhsUser struct {
	UserID   string `json:"userId"`
	Nickname string `json:"nickname,omitempty"`
}

func (u *xhsUser) UnmarshalJSON(data []byte) error {
	var raw struct {
		UserID   string `json:"userId"`
		Nickname string `json:"nickname"`
		NickName string `json:"nickName"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	u.UserID = raw.UserID
	u.Nickname = raw.Nickname
	if u.Nickname == "" {
		u.Nickname = raw.NickName
	}
	return nil
}

type interactInfo struct {
	Liked          bool   `json:"liked"`
	LikedCount     string `json:"likedCount,omitempty"`
	SharedCount    string `json:"sharedCount,omitempty"`
	CommentCount   string `json:"commentCount,omitempty"`
	CollectedCount string `json:"collectedCount,omitempty"`
	Collected      bool   `json:"collected"`
}

type feedDetailResponse struct {
	Note     feedDetail  `json:"note"`
	Comments commentList `json:"comments"`
}

type feedDetail struct {
	NoteID       string            `json:"noteId"`
	Title        string            `json:"title"`
	Desc         string            `json:"desc"`
	Type         string            `json:"type"`
	User         xhsUser           `json:"user"`
	InteractInfo interactInfo      `json:"interactInfo"`
	ImageList    []detailImageInfo `json:"imageList"`
	Video        *videoDetail      `json:"video,omitempty"`
}

// videoDetail holds a compact summary extracted from the page's raw video payload
// so codec/VMAF/PSNR/backup-stream telemetry does not bloat LLM context.
type videoDetail struct {
	Duration  int                        `json:"duration,omitempty"`
	URL       string                     `json:"url,omitempty"`
	Width     int                        `json:"width,omitempty"`
	Height    int                        `json:"height,omitempty"`
	Format    string                     `json:"format,omitempty"`
	Subtitles map[string][]videoSubtitle `json:"subtitles,omitempty"`
}

func (v *videoDetail) UnmarshalJSON(data []byte) error {
	var raw struct {
		Capa struct {
			Duration int `json:"duration"`
		} `json:"capa"`
		Media struct {
			Video struct {
				Duration int `json:"duration"`
			} `json:"video"`
			Stream map[string][]struct {
				MasterURL     string `json:"masterUrl"`
				Format        string `json:"format"`
				Width         int    `json:"width"`
				Height        int    `json:"height"`
				Duration      int    `json:"duration"`
				DefaultStream int    `json:"defaultStream"`
			} `json:"stream"`
		} `json:"media"`
		MediaV2   string                     `json:"mediaV2"`
		Subtitles map[string][]videoSubtitle `json:"subtitles"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	v.Duration = raw.Capa.Duration
	if v.Duration == 0 {
		v.Duration = raw.Media.Video.Duration
	}
	// Pick one primary stream: prefer defaultStream, then h264, then first available.
	pickStream := func(codec string) bool {
		for _, s := range raw.Media.Stream[codec] {
			if s.MasterURL == "" {
				continue
			}
			if v.URL == "" || s.DefaultStream == 1 {
				v.URL, v.Width, v.Height, v.Format = s.MasterURL, s.Width, s.Height, s.Format
				if v.Duration == 0 {
					v.Duration = s.Duration
				}
				if s.DefaultStream == 1 {
					return true
				}
			}
		}
		return false
	}
	if !pickStream("h264") {
		for codec := range raw.Media.Stream {
			if codec != "h264" && pickStream(codec) {
				break
			}
		}
	}
	v.Subtitles = raw.Subtitles
	if raw.MediaV2 != "" {
		var v2 struct {
			Video struct {
				Subtitles map[string][]videoSubtitle `json:"subtitles"`
			} `json:"video"`
		}
		if json.Unmarshal([]byte(raw.MediaV2), &v2) == nil && len(v2.Video.Subtitles) > 0 {
			v.Subtitles = v2.Video.Subtitles
		}
	}
	return nil
}

type videoSubtitle struct {
	URL      string `json:"url"`
	Language string `json:"language,omitempty"`
}

type detailImageInfo struct {
	URL       string `json:"url"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
	LivePhoto bool   `json:"livePhoto,omitempty"`
}

func (img *detailImageInfo) UnmarshalJSON(data []byte) error {
	var raw struct {
		URL        string `json:"url"`
		URLDefault string `json:"urlDefault"`
		URLPre     string `json:"urlPre"`
		Width      int    `json:"width"`
		Height     int    `json:"height"`
		LivePhoto  bool   `json:"livePhoto"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	img.Width = raw.Width
	img.Height = raw.Height
	img.LivePhoto = raw.LivePhoto
	img.URL = raw.URLDefault
	if img.URL == "" {
		img.URL = raw.URL
	}
	if img.URL == "" {
		img.URL = raw.URLPre
	}
	return nil
}

type commentList struct {
	List    []comment `json:"list"`
	HasMore bool      `json:"hasMore"`
}

type comment struct {
	ID              string    `json:"id"`
	Content         string    `json:"content"`
	LikeCount       string    `json:"likeCount,omitempty"`
	CreateTime      int64     `json:"createTime,omitempty"`
	IPLocation      string    `json:"ipLocation,omitempty"`
	Liked           bool      `json:"liked,omitempty"`
	UserInfo        xhsUser   `json:"userInfo"`
	SubCommentCount string    `json:"subCommentCount,omitempty"`
	SubComments     []comment `json:"subComments,omitempty"`
}

type userProfileResponse struct {
	UserBasicInfo userBasicInfo     `json:"userBasicInfo"`
	Interactions  []userInteraction `json:"interactions"`
	Feeds         []feed            `json:"feeds"`
}

type userBasicInfo struct {
	Gender     int    `json:"gender,omitempty"`
	IPLocation string `json:"ipLocation,omitempty"`
	Desc       string `json:"desc,omitempty"`
	Nickname   string `json:"nickname,omitempty"`
	RedID      string `json:"redId,omitempty"`
}

type userInteraction struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Count string `json:"count"`
}
