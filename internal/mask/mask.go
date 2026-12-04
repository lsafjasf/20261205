// Package mask 负责敏感字段脱敏。
//
// 脱敏策略基于 HMAC-SHA256 的稳定令牌：同一原始值在同一部署内始终
// 得到同一令牌，因此跨事件（提示词、检索、工具、响应、人工处置）的
// 关联关系在脱敏后仍然成立；盐值仅保存在本地数据目录，未持有盐值
// 无法由令牌反推原始值。
package mask

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"secfeed/internal/model"
)

// sensitiveKeys 是按敏感字段名匹配的键（小写、统一替换 _ / - / . 后比较）。
var sensitiveKeys = map[string]bool{
	"password": true, "passwd": true, "secret": true, "token": true,
	"accesstoken": true, "refreshtoken": true, "apikey": true,
	"authorization": true, "cookie": true, "sessionid": true,
	"email": true, "phone": true, "mobile": true, "idcard": true,
	"identitycard": true, "bankcard": true, "cardnumber": true,
	"creditcard": true, "account": true, "username": true,
	"userid": true, "privatedata": true,
}

// contentPatterns 用于扫描字符串正文内嵌的敏感数据。
// 顺序即匹配优先级。
var contentPatterns = []struct {
	label string
	re    *regexp.Regexp
}{
	{"email", regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`)},
	{"card", regexp.MustCompile(`\b(?:\d[ \-]?){13,19}\d\b`)},
	{"idcard", regexp.MustCompile(`\b\d{17}[\dXx]\b`)},
	{"phone", regexp.MustCompile(`\b1[3-9]\d{9}\b`)},
	{"ipv4", regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)},
	{"bearer", regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9\-\._~+/]+=*`)},
	{"secretkv", regexp.MustCompile(`(?i)(?:api[_-]?key|secret|token|password)\s*[:=]\s*["']?[A-Za-z0-9\-\._~+/]{6,}["']?`)},
	{"apikey", regexp.MustCompile(`\bsk-[A-Za-z]+-[A-Za-z0-9]{16,}\b`)},
	{"longtoken", regexp.MustCompile(`\b[A-Za-z0-9]{32,}\b`)},
}

// Masker 是并发安全的脱敏器。
type Masker struct {
	mu        sync.RWMutex
	salt      []byte
	reuse     map[string]int
	totalHits int
}

// New 创建脱敏器，salt 为 HMAC 盐值（通常来自本地数据目录的盐文件）。
func New(salt []byte) *Masker {
	return &Masker{
		salt:  append([]byte(nil), salt...),
		reuse: make(map[string]int),
	}
}

// LoadOrCreateSalt 读取盐文件；不存在则生成 32 字节随机盐并原子写入。
func LoadOrCreateSalt(dataDir string) ([]byte, error) {
	path := filepath.Join(dataDir, "mask.salt")
	if raw, err := os.ReadFile(path); err == nil {
		salt, err := hex.DecodeString(strings.TrimSpace(string(raw)))
		if err != nil || len(salt) == 0 {
			return nil, fmt.Errorf("mask: 盐文件损坏: %w", err)
		}
		return salt, nil
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	salt := make([]byte, 32)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return nil, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(hex.EncodeToString(salt)), 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return nil, err
	}
	return salt, nil
}

// Token 返回原始值对应的稳定脱敏令牌，label 用于区分敏感类别。
func (m *Masker) Token(label, value string) string {
	h := hmac.New(sha256.New, m.salt)
	h.Write([]byte(label))
	h.Write([]byte{0})
	h.Write([]byte(value))
	token := "TOK_" + label + "_" + hex.EncodeToString(h.Sum(nil))[:16]

	m.mu.Lock()
	m.reuse[token]++
	m.totalHits++
	m.mu.Unlock()
	return token
}

// MaskValue 对命名字段进行脱敏：键敏感则整值令牌化，否则扫描正文。
func (m *Masker) MaskValue(key, value string) string {
	if sensitiveKeys[normalizeKey(key)] {
		return m.Token(keyLabel(key), value)
	}
	return m.MaskContent(value)
}

// MaskContent 扫描字符串正文中的敏感数据并替换为稳定令牌。
func (m *Masker) MaskContent(value string) string {
	for _, p := range contentPatterns {
		value = p.re.ReplaceAllStringFunc(value, func(match string) string {
			return m.Token(p.label, match)
		})
	}
	return value
}

// MaskMap 递归脱敏 map / slice 结构，返回深拷贝，不修改入参。
func (m *Masker) MaskMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = m.maskAny(k, v)
	}
	return out
}

func (m *Masker) maskAny(key string, v any) any {
	switch val := v.(type) {
	case string:
		return m.MaskValue(key, val)
	case map[string]any:
		return m.MaskMap(val)
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = m.maskAny(key, item)
		}
		return out
	default:
		return v
	}
}

// MaskEvents 批量脱敏事件，返回新切片（深拷贝）。
func (m *Masker) MaskEvents(events []model.Event) []model.Event {
	out := make([]model.Event, len(events))
	for i, ev := range events {
		ev.Payload = m.MaskMap(ev.Payload)
		out[i] = ev
	}
	return out
}

// Stats 描述脱敏令牌的复用情况：复用次数越多，说明脱敏后仍保留的
// 跨事件关联越强。
type Stats struct {
	TotalHits    int            `json:"total_hits"`
	UniqueTokens int            `json:"unique_tokens"`
	Reuse        map[string]int `json:"reuse"`
}

// Stats 返回脱敏统计的快照。
func (m *Masker) Stats() Stats {
	m.mu.RLock()
	defer m.mu.RUnlock()
	reuse := make(map[string]int, len(m.reuse))
	for k, v := range m.reuse {
		reuse[k] = v
	}
	return Stats{TotalHits: m.totalHits, UniqueTokens: len(reuse), Reuse: reuse}
}

// ReusedTokens 返回复用次数 >= 2 的令牌（按令牌名排序），
// 用于在事件页上展示“脱敏后关系仍在”的证据。
func (m *Masker) ReusedTokens() map[string]int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[string]int)
	for token, n := range m.reuse {
		if n >= 2 {
			out[token] = n
		}
	}
	return out
}

func normalizeKey(key string) string {
	key = strings.ToLower(key)
	return strings.NewReplacer("_", "", "-", "", ".", "").Replace(key)
}

func keyLabel(key string) string {
	n := normalizeKey(key)
	switch n {
	case "email":
		return "email"
	case "phone", "mobile":
		return "phone"
	case "idcard", "identitycard":
		return "idcard"
	case "bankcard", "cardnumber", "creditcard":
		return "card"
	default:
		return "field"
	}
}

// MarshalIndent 是供调试使用的 JSON 缩进辅助。
func MarshalIndent(v any) ([]byte, error) {
	return json.MarshalIndent(v, "", "  ")
}

// SortedReuseKeys 返回排序后的复用令牌，保证输出稳定。
func SortedReuseKeys(reuse map[string]int) []string {
	keys := make([]string, 0, len(reuse))
	for k := range reuse {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
