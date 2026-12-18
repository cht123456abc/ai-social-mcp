package social

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"sync"

	"github.com/cht123456abc/ai-social-mcp/sites"
)

const Inspect = "inspect"

// PlatformMeta describes a built-in platform's static metadata shared across
// driver registration, smart-browser domain allowlists, verification, and tests.
type PlatformMeta struct {
	Name           string
	EnvPrefix      string
	Source         string
	VerifyHome     string
	AllowedDomains []string
	HasWrites      bool
}

// BuiltinPlatforms is the single source of truth for built-in platforms.
// Go-native platforms with complex write workflows live here; declarative
// read-only platforms are auto-derived from embedded sites/*/site.json packs.
var BuiltinPlatforms = func() []PlatformMeta {
	base := []PlatformMeta{
		{
			Name:           "xiaohongshu",
			EnvPrefix:      "AI_SOCIAL_XHS",
			Source:         "xhs-rod",
			VerifyHome:     "https://www.xiaohongshu.com/explore",
			AllowedDomains: []string{"xiaohongshu.com", "xhscdn.com"},
			HasWrites:      true,
		},
		{
			Name:           "douyin",
			EnvPrefix:      "AI_SOCIAL_DOUYIN",
			Source:         "douyin-rod",
			VerifyHome:     "https://creator.douyin.com/",
			AllowedDomains: []string{"douyin.com", "iesdouyin.com", "bytedance.com", "oceanengine.com"},
			HasWrites:      true,
		},
		{
			Name:           "wechat_channels",
			EnvPrefix:      "AI_SOCIAL_CHANNELS",
			Source:         "wechat_channels-rod",
			VerifyHome:     "https://channels.weixin.qq.com/platform",
			AllowedDomains: []string{"channels.weixin.qq.com", "weixin.qq.com", "qq.com"},
			HasWrites:      true,
		},
	}
	for _, rawSpec := range sites.BuiltinSpecs() {
		spec := rawSpec.WithDefaults()
		base = append(base, PlatformMeta{
			Name:           spec.Platform,
			EnvPrefix:      spec.EffectiveEnvPrefix(),
			Source:         spec.Platform + "-rod",
			VerifyHome:     spec.VerifyHomeURL(),
			AllowedDomains: append([]string(nil), spec.AllowedDomains...),
			HasWrites:      false,
		})
	}
	return base
}()

// Platforms lists the built-in platform identifiers derived from BuiltinPlatforms.
var Platforms = func() []string {
	out := make([]string, len(BuiltinPlatforms))
	for i, p := range BuiltinPlatforms {
		out[i] = p.Name
	}
	return out
}()

var (
	localMetaMu    sync.RWMutex
	localPlatforms = map[string]PlatformMeta{}
)

// RegisterLocalPlatform registers or updates metadata for a hot-loaded local
// declarative site pack (never overrides a built-in platform).
func RegisterLocalPlatform(meta PlatformMeta) {
	if IsBuiltinPlatform(meta.Name) || strings.TrimSpace(meta.Name) == "" {
		return
	}
	localMetaMu.Lock()
	localPlatforms[meta.Name] = meta
	localMetaMu.Unlock()
}

// IsBuiltinPlatform reports whether name is a built-in platform.
func IsBuiltinPlatform(name string) bool {
	for _, p := range BuiltinPlatforms {
		if p.Name == name {
			return true
		}
	}
	return false
}

// LookupPlatform returns metadata for a built-in or hot-loaded local platform.
func LookupPlatform(name string) (PlatformMeta, bool) {
	for _, p := range BuiltinPlatforms {
		if p.Name == name {
			return p, true
		}
	}
	localMetaMu.RLock()
	meta, ok := localPlatforms[name]
	localMetaMu.RUnlock()
	return meta, ok
}

type Target struct {
	Platform string `json:"platform" jsonschema:"platform or platform:profile (e.g. xiaohongshu, xiaohongshu:work)"`
}
type Search struct {
	Platform string  `json:"platform"`
	Account  string  `json:"account"`
	Keyword  string  `json:"keyword"`
	Filters  Filters `json:"filters,omitempty"`
}
// Video holds publication content for both video and image posts.
// Field names and JSON tags remain stable to preserve tasks.sqlite OperationID hashes.
type Video struct {
	Platform string   `json:"platform"`
	Account  string   `json:"account" jsonschema:"Exact ID from social_inspect"`
	Video    string   `json:"video,omitempty"`
	Title    string   `json:"title"`
	Content  string   `json:"content,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Key      string   `json:"key" jsonschema:"Stable idempotency key for this intent"`
}

// Avoid shadowing the JSON video field during embedded schema inference.
type VideoInput = Video
type PublishRequest struct {
	Options
	VideoInput
	Confirm bool `json:"confirm" jsonschema:"Explicit authorization for this publication"`
}
type Task struct {
	Verify *PublicationReview `json:"verify,omitempty"`
	ID     string             `json:"task_id"`
}
type Item struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}
type Result struct {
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
	Items        []Item   `json:"items,omitempty"`
	ID           string   `json:"task_id,omitempty"`
	Receipt      string   `json:"receipt,omitempty"`
	Code         string   `json:"code,omitempty"`
	Stage        string   `json:"stage,omitempty"`
	Advice       string   `json:"advice,omitempty"`
	Reused       bool     `json:"reused,omitempty"`
}

func Fail(code, stage, advice string) Result {
	return Result{State: "failed", Submission: "not_sent", Code: code, Stage: stage, Advice: advice}
}
func Uncertain(id string) Result {
	return Result{ID: id, State: "unknown", Submission: "unknown", Code: "verify_first", Stage: "receipt", Advice: "按任务号核对原端记录，禁止重试或切换渠道重新提交。"}
}
func Success() Result { return Result{State: "ok", Submission: "not_sent"} }
func Digest(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func Valid(s string, max int) bool { return len(s) <= max && strings.TrimSpace(s) != "" }
func platformOK(p string) bool     { return slices.Contains(Platforms, p) }

func DataResult(account string, data map[string]any) Result {
	r := Success()
	r.Account = account
	r.Data = data
	return r
}
func Receipt(c Command, ref, state string) Result {
	return Result{State: state, Submission: state, Receipt: ref, Action: c.Op, Account: c.Account}
}
func PageError() Result {
	return Fail("page_changed", "read", "页面结构或响应不符合预期。停止操作，检查网页适配器。")
}
