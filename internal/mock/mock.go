// Package mock 提供本地 mock 数据的加载能力。
// 引用与错误提示文本全部来自仓库内的 JSON 文件，不访问任何外部服务。
package mock

import (
	"encoding/json"
	"fmt"
	"os"
)

// Citation 描述一条可读的引用来源。
type Citation struct {
	ID      string `json:"id"`
	Index   int    `json:"index"`
	Title   string `json:"title"`
	Source  string `json:"source"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
}

type citationFile struct {
	Citations []Citation `json:"citations"`
}

// ErrorText 描述一条错误或等待状态的可读文本。
type ErrorText struct {
	Code    string `json:"code"`
	Label   string `json:"label"`
	Message string `json:"message"`
	Hint    string `json:"hint,omitempty"`
}

type errorFile struct {
	Waiting ErrorText   `json:"waiting"`
	Errors  []ErrorText `json:"errors"`
}

// Store 持有从本地文件加载的 mock 内容。
type Store struct {
	Citations []Citation
	Waiting   ErrorText
	Errors    map[string]ErrorText
}

// Load 从 dataDir 读取 citations.json 与 errors.json。
func Load(dataDir string) (*Store, error) {
	store := &Store{Errors: make(map[string]ErrorText)}

	var citations citationFile
	if err := readJSON(dataDir, "citations.json", &citations); err != nil {
		return nil, err
	}
	store.Citations = citations.Citations

	var errors errorFile
	if err := readJSON(dataDir, "errors.json", &errors); err != nil {
		return nil, err
	}
	store.Waiting = errors.Waiting
	for _, item := range errors.Errors {
		store.Errors[item.Code] = item
	}

	return store, nil
}

// Error 按 code 返回错误文本，找不到时返回 ok=false。
func (s *Store) Error(code string) (ErrorText, bool) {
	item, ok := s.Errors[code]
	return item, ok
}

func readJSON(dir, name string, target any) error {
	raw, err := os.ReadFile(dir + "/" + name)
	if err != nil {
		return fmt.Errorf("读取 mock 文件 %s: %w", name, err)
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("解析 mock 文件 %s: %w", name, err)
	}
	return nil
}
