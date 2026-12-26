package social

const Version = "3.12.0"

type Scope struct {
	Platform string `json:"platform"`
	Account  string `json:"account,omitempty"`
	Action   string `json:"action"`
	Confirm  bool   `json:"confirm,omitempty"`
}
type ConnectArgs struct {
	Platform string `json:"platform" jsonschema:"小写标识"`
	URL      string `json:"url,omitempty" jsonschema:"首次必填官方 HTTPS 首页（仅域名）"`
	Relogin  bool   `json:"relogin,omitempty"`
}
type Authorization struct {
	ResumeTask string   `json:"resume_task,omitempty"`
	Account    string   `json:"account"`
	Confirm    bool     `json:"confirm,omitempty"`
	Values     []string `json:"values,omitempty"`
	Files      []string `json:"files,omitempty"`
}

// Backend is scoped to one browser task. Fields describe boundaries and
// evidence, never executable code or a sequence of UI actions.
type Backend struct {
	Pages        []string `json:"pages,omitempty"`
	Prepare      []string `json:"prepare,omitempty"`
	SubmitOrigin string   `json:"submit_origin,omitempty"`
	CheckURL     string   `json:"check_url,omitempty"`
	Record       string   `json:"record,omitempty"`
	Before       string   `json:"before,omitempty"`
	After        string   `json:"after,omitempty"`
}

type BrowserArgs struct {
	Backend   *Backend       `json:"backend,omitempty"`
	Grant     string         `json:"grant,omitempty"`
	Authorize *Authorization `json:"authorize,omitempty"`
	Op        string         `json:"op,omitempty"`
	Ref       string         `json:"ref,omitempty"`
	Platform  string         `json:"platform"`
	Action    string         `json:"action"`
	URL       string         `json:"url,omitempty"`
	Business  string         `json:"business,omitempty" jsonschema:"2–4 段小写英文点分名称"`
	Key       string         `json:"key,omitempty"`
	Text      string         `json:"text,omitempty"`
	FullPage  bool           `json:"full_page,omitempty"`
	WaitMS    int            `json:"wait_ms,omitempty"`
	Limit     int            `json:"limit,omitempty"`
}

func Unsupported() Result { return Fail("unsupported", "capability", "该平台没有此能力。") }

func (b Backend) Empty() bool {
	return len(b.Pages) == 0 && len(b.Prepare) == 0 && b.SubmitOrigin == "" && b.CheckURL == "" && b.Record == "" && b.Before == "" && b.After == ""
}
