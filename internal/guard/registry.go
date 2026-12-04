package guard

import "net/url"

// Registry 是本地维护的可信来源登记：评测语料中所有合法来源都必须在此登记。
// 它是离线 mock 评测的“来源白名单”，不访问网络。
type Registry struct {
	// Origins 以 URL host 为键，值为可信发布者名称。
	Origins map[string]string `json:"origins"`
	// DOIPrefixes 以 DOI 前缀（如 10.1234）为键，登记允许的标识符前缀。
	DOIPrefixes map[string]string `json:"doi_prefixes"`
}

// NewRegistry 返回内置的本地可信来源登记。
func NewRegistry() *Registry {
	return &Registry{
		Origins: map[string]string{
			"go.dev":           "Go 官方文档",
			"pkg.go.dev":       "Go 包官方文档 (pkg.go.dev)",
			"proxy.golang.org": "Go 模块代理官方服务",
			"eng-wiki.local":   "内部工程 Wiki（本地登记）",
		},
		DOIPrefixes: map[string]string{
			"10.0000": "评测登记的示例 DOI 前缀",
		},
	}
}

// HostOf 解析 URL 的 host（去掉端口与大小写）。
func HostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return ""
	}
	return normalizeHost(u.Host)
}

func normalizeHost(h string) string {
	if i := indexByte(h, ':'); i >= 0 {
		h = h[:i]
	}
	return lowerASCII(h)
}

func indexByte(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}

func lowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// KnownOrigin 判断 URL host 是否在可信登记中，返回发布者名称。
func (r *Registry) KnownOrigin(rawURL string) (string, bool) {
	if r == nil {
		return "", false
	}
	host := HostOf(rawURL)
	if host == "" {
		return "", false
	}
	name, ok := r.Origins[host]
	return name, ok
}

// KnownDOIPrefix 判断 DOI 前缀是否已登记。
func (r *Registry) KnownDOIPrefix(doi string) (string, bool) {
	if r == nil {
		return "", false
	}
	for prefix, name := range r.DOIPrefixes {
		if len(doi) >= len(prefix) && doi[:len(prefix)] == prefix {
			return name, true
		}
	}
	return "", false
}

// DOIFromURL 从 doi.org 链接中提取 DOI 本体。
func DOIFromURL(rawURL string) string {
	host := HostOf(rawURL)
	if host != "doi.org" {
		return ""
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return trimSlash(u.Path)
}

func trimSlash(s string) string {
	for len(s) > 0 && s[0] == '/' {
		s = s[1:]
	}
	return s
}
