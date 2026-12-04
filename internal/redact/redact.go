// Package redact applies per-field masking policies based on the
// caller's permission level. Standard library only.
package redact

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"sessionexport/internal/session"
)

// Level is a permission tier. Higher privilege sees more raw data.
type Level string

const (
	LevelFull     Level = "full"     // administrators: nothing hidden
	LevelInternal Level = "internal" // staff: partial masking
	LevelPublic   Level = "public"   // external sharing: heavy masking
)

// Levels lists every tier from most to least privileged.
var Levels = []Level{LevelFull, LevelInternal, LevelPublic}

// Strategy is how a single field is treated at a given level.
type Strategy string

const (
	Keep   Strategy = "keep"   // export as-is
	Mask   Strategy = "mask"   // keep a recognizable prefix, hide the rest
	Hash   Strategy = "hash"   // replace with a stable sha256 fingerprint
	Drop   Strategy = "drop"   // remove the field entirely
	Redact Strategy = "redact" // replace with [REDACTED]
)

// FieldPolicy describes one sensitive field and its strategy per level.
type FieldPolicy struct {
	Field       string             `json:"field"`
	Description string             `json:"description"`
	Strategies  map[Level]Strategy `json:"strategies"`
}

// Policies is the single source of truth for field masking. The exporter
// and the HTML preview page both render from this table.
var Policies = []FieldPolicy{
	{Field: "session.owner_id", Description: "会话所有者 ID", Strategies: map[Level]Strategy{
		LevelFull: Keep, LevelInternal: Hash, LevelPublic: Drop}},
	{Field: "message.author_email", Description: "消息作者邮箱", Strategies: map[Level]Strategy{
		LevelFull: Keep, LevelInternal: Mask, LevelPublic: Hash}},
	{Field: "message.client_ip", Description: "消息来源客户端 IP", Strategies: map[Level]Strategy{
		LevelFull: Keep, LevelInternal: Mask, LevelPublic: Drop}},
	{Field: "message.content", Description: "消息正文", Strategies: map[Level]Strategy{
		LevelFull: Keep, LevelInternal: Keep, LevelPublic: Keep}},
	{Field: "tool_call.arguments", Description: "工具调用参数", Strategies: map[Level]Strategy{
		LevelFull: Keep, LevelInternal: Keep, LevelPublic: Redact}},
	{Field: "tool_call.api_token", Description: "工具调用携带的 API 令牌", Strategies: map[Level]Strategy{
		LevelFull: Hash, LevelInternal: Drop, LevelPublic: Drop}},
	{Field: "tool_call.result", Description: "工具调用返回结果", Strategies: map[Level]Strategy{
		LevelFull: Keep, LevelInternal: Keep, LevelPublic: Redact}},
	{Field: "model.internal_endpoint", Description: "模型内部接入地址", Strategies: map[Level]Strategy{
		LevelFull: Keep, LevelInternal: Drop, LevelPublic: Drop}},
	{Field: "human_edit.editor", Description: "人工编辑者标识", Strategies: map[Level]Strategy{
		LevelFull: Keep, LevelInternal: Mask, LevelPublic: Hash}},
}

// StrategyFor returns the strategy configured for a field at a level.
// Unknown fields default to Keep.
func StrategyFor(field string, level Level) Strategy {
	for _, p := range Policies {
		if p.Field == field {
			if s, ok := p.Strategies[level]; ok {
				return s
			}
		}
	}
	return Keep
}

// Apply runs one strategy against a single string value.
func ApplyString(s Strategy, value string) string {
	if value == "" {
		return ""
	}
	switch s {
	case Keep:
		return value
	case Mask:
		return mask(value)
	case Hash:
		sum := sha256.Sum256([]byte(value))
		return "sha256:" + hex.EncodeToString(sum[:])[:12]
	case Drop:
		return ""
	case Redact:
		return "[REDACTED]"
	default:
		return value
	}
}

func mask(v string) string {
	if strings.Contains(v, "@") { // email: keep first char and domain
		parts := strings.SplitN(v, "@", 2)
		name := parts[0]
		if len(name) > 0 {
			name = name[:1] + "***"
		}
		return name + "@" + parts[1]
	}
	if strings.Count(v, ".") == 3 { // IPv4: keep first octet
		return strings.SplitN(v, ".", 2)[0] + ".*.*.*"
	}
	if len(v) <= 2 {
		return "**"
	}
	return v[:2] + "***"
}

// Session returns a redacted deep copy of s for the given level.
func Session(s session.Session, level Level) session.Session {
	out := s
	out.OwnerID = ApplyString(StrategyFor("session.owner_id", level), s.OwnerID)
	out.Messages = make([]session.Message, len(s.Messages))
	for i, m := range s.Messages {
		nm := m
		nm.AuthorEmail = ApplyString(StrategyFor("message.author_email", level), m.AuthorEmail)
		nm.ClientIP = ApplyString(StrategyFor("message.client_ip", level), m.ClientIP)
		nm.Content = ApplyString(StrategyFor("message.content", level), m.Content)
		nm.Citations = append([]session.Citation(nil), m.Citations...)
		nm.ToolCalls = make([]session.ToolCall, len(m.ToolCalls))
		for j, tc := range m.ToolCalls {
			ntc := tc
			ntc.Arguments = ApplyString(StrategyFor("tool_call.arguments", level), tc.Arguments)
			ntc.APIToken = ApplyString(StrategyFor("tool_call.api_token", level), tc.APIToken)
			ntc.Result = ApplyString(StrategyFor("tool_call.result", level), tc.Result)
			nm.ToolCalls[j] = ntc
		}
		out.Messages[i] = nm
	}
	return out
}

// ModelVersions returns redacted copies of model version records.
func ModelVersions(in []session.ModelVersion, level Level) []session.ModelVersion {
	out := make([]session.ModelVersion, len(in))
	for i, mv := range in {
		nmv := mv
		nmv.InternalEndpoint = ApplyString(StrategyFor("model.internal_endpoint", level), mv.InternalEndpoint)
		out[i] = nmv
	}
	return out
}

// HumanEdits returns redacted copies of human edit summaries.
func HumanEdits(in []session.HumanEditSummary, level Level) []session.HumanEditSummary {
	out := make([]session.HumanEditSummary, len(in))
	for i, e := range in {
		ne := e
		ne.Editor = ApplyString(StrategyFor("human_edit.editor", level), e.Editor)
		out[i] = ne
	}
	return out
}
