package social

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

const Inspect = "inspect"

type Task struct {
	ID     string         `json:"task_id"`
	Verify map[string]any `json:"verify,omitempty"`
}
type Result struct {
	option         *alternative
	Data           map[string]any `json:"data,omitempty"`
	Next           string         `json:"next,omitempty"`
	AdapterVersion string         `json:"adapter_version,omitempty"`

	State        string   `json:"state"`
	Submission   string   `json:"submission"`
	Platform     string   `json:"platform,omitempty"`
	Action       string   `json:"action,omitempty"`
	Source       string   `json:"source,omitempty"`
	Account      string   `json:"account,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`

	ID      string `json:"task_id,omitempty"`
	Receipt string `json:"receipt,omitempty"`
	Code    string `json:"code,omitempty"`
	Stage   string `json:"stage,omitempty"`
	Advice  string `json:"advice,omitempty"`
}

func Fail(code, stage, advice string) Result {
	return Result{State: "failed", Submission: "not_sent", Code: code, Stage: stage, Advice: advice}
}
func Uncertain(id string) Result {
	return Result{ID: id, State: "unknown", Submission: "unknown", Code: "verify_first", Stage: "receipt", Advice: "按任务号核对原端记录。"}
}
func Success() Result { return Result{State: "ok", Submission: "not_sent"} }
func Digest(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func Valid(s string, max int) bool { return len(s) <= max && strings.TrimSpace(s) != "" }

func DataResult(account string, data map[string]any) Result {
	r := Success()
	r.Account = account
	r.Data = data
	return r
}
func Verified(account, ref string) Result {
	return Result{State: "verified", Submission: "verified", Account: account, Receipt: ref}
}

var ErrBrowserSandbox = errors.New("当前 macOS 命令沙箱无法启动 Chrome。请使用已连接的 MCP 服务，或在允许启动应用的环境运行。")

func BrowserUnavailable(stage string, err error) Result {
	advice := "检查 Chrome 与会话占用。"
	if errors.Is(err, ErrBrowserSandbox) {
		advice = ErrBrowserSandbox.Error()
	}
	return Fail("browser_unavailable", stage, advice)
}

func PageError() Result {
	return Fail("page_changed", "read", "页面结构或响应不符合预期。停止操作，检查网页适配器。")
}
