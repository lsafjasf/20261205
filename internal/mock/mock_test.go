package mock

import (
	"testing"
)

const (
	currentPath  = "../../testdata/snapshot_current.json"
	proposedPath = "../../testdata/snapshot_proposed.json"
)

func TestFileSourceLoadsFixedSamples(t *testing.T) {
	source := FileSource{CurrentPath: currentPath, ProposedPath: proposedPath}
	base, err := source.LoadCurrent()
	if err != nil {
		t.Fatalf("加载当前样本失败: %v", err)
	}
	proposed, err := source.LoadProposed()
	if err != nil {
		t.Fatalf("加载拟议样本失败: %v", err)
	}
	if base.PolicyID == "" || proposed.PolicyID == "" {
		t.Fatal("样本策略 ID 不应为空")
	}
	if base.PolicyID == proposed.PolicyID {
		t.Fatal("基线与拟议样本应使用不同策略 ID")
	}
}

func TestHTTPSourceReadsMockServer(t *testing.T) {
	server, err := NewServer(currentPath, proposedPath)
	if err != nil {
		t.Fatalf("启动 mock 服务失败: %v", err)
	}
	defer server.Close()

	source := HTTPSource{BaseURL: server.URL}
	base, err := source.LoadCurrent()
	if err != nil {
		t.Fatalf("通过 mock 服务加载当前样本失败: %v", err)
	}
	proposed, err := source.LoadProposed()
	if err != nil {
		t.Fatalf("通过 mock 服务加载拟议样本失败: %v", err)
	}

	if got := len(base.Rules); got != 5 {
		t.Errorf("基线规则数 = %d, 期望 5", got)
	}
	if got := len(proposed.Rules); got != 7 {
		t.Errorf("拟议规则数 = %d, 期望 7", got)
	}
	if got := len(proposed.Tasks); got != 2 {
		t.Errorf("任务数 = %d, 期望 2", got)
	}
}
