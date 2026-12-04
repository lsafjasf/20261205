package review

import (
	"os"
	"path/filepath"
	"testing"

	"policyreview/internal/mock"
)

func TestRunWithFixedSampleAndWriteOutputs(t *testing.T) {
	source := mock.FileSource{
		CurrentPath:  "../../testdata/snapshot_current.json",
		ProposedPath: "../../testdata/snapshot_proposed.json",
	}
	base, err := source.LoadCurrent()
	if err != nil {
		t.Fatalf("加载基线样本失败: %v", err)
	}
	proposed, err := source.LoadProposed()
	if err != nil {
		t.Fatalf("加载拟议样本失败: %v", err)
	}

	result, err := Run(base, proposed)
	if err != nil {
		t.Fatalf("评审执行失败: %v", err)
	}

	if len(result.Report.Added) != 2 {
		t.Errorf("新增规则数 = %d, 期望 2", len(result.Report.Added))
	}
	if len(result.Report.Invalidated) != 1 {
		t.Errorf("失效规则数 = %d, 期望 1", len(result.Report.Invalidated))
	}
	if len(result.Report.Conflicted) != 2 {
		t.Errorf("冲突规则组数 = %d, 期望 2", len(result.Report.Conflicted))
	}

	var runningPinned bool
	for _, task := range result.Assessment.Tasks {
		if task.Scope.ID == "task-long-001" && task.Pinned {
			runningPinned = true
		}
	}
	if !runningPinned {
		t.Error("运行中任务 task-long-001 应固定在启动时策略")
	}

	dir := t.TempDir()
	written, err := WriteOutputs(dir, result)
	if err != nil {
		t.Fatalf("写入输出失败: %v", err)
	}
	expected := map[string]bool{
		FileAdded: false, FileInvalidated: false, FileConflicted: false,
		FileImpact: false, FileSummary: false,
	}
	for _, path := range written {
		expected[filepath.Base(path)] = true
		info, statErr := os.Stat(path)
		if statErr != nil || info.Size() == 0 {
			t.Errorf("输出文件 %s 未正常写入", path)
		}
	}
	for name, ok := range expected {
		if !ok {
			t.Errorf("缺少输出文件 %s", name)
		}
	}
}
