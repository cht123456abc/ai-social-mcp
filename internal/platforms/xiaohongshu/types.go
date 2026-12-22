package xiaohongshu

import "errors"

var (
	errVerificationRequired = errors.New("verification required")
	errLoginRequired        = errors.New("login required")
)

type currentUserInfo struct {
	Nickname string `json:"nickname"`
	UserID   string `json:"userId"`
}

type feed struct {
	ID        string   `json:"id"`
	ModelType string   `json:"modelType"`
	NoteCard  noteCard `json:"noteCard"`
}

const modelTypeNote = "note"

type noteCard struct {
	Type         string  `json:"type"`
	DisplayTitle string  `json:"displayTitle"`
	User         xhsUser `json:"user"`
}

type xhsUser struct {
	UserID string `json:"userId"`
}
