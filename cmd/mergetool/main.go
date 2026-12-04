// mergetool demonstrates the full concurrent paragraph-merge workflow:
// local mock drafts from two editors, concurrent three-way merging with
// semantic conflict marking, owner-recorded conflict resolution, JSON
// version snapshots and paragraph-level rollback.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"paragraphmerge/internal/content"
	"paragraphmerge/internal/merge"
	"paragraphmerge/internal/source"
	"paragraphmerge/internal/version"
)

func main() {
	dataDir := flag.String("data", "data", "directory for JSON version and rollback files")
	owner := flag.String("owner", "zhang.wei", "merge owner responsible for conflict decisions")
	flag.Parse()

	if err := run(*dataDir, *owner); err != nil {
		fmt.Fprintf(os.Stderr, "mergetool failed: %v\n", err)
		os.Exit(1)
	}
}

func run(dataDir, owner string) error {
	ctx := context.Background()

	base := content.MockBaseDraft()
	draftA := content.MockEditorADraft()
	draftB := content.MockEditorBDraft()
	provider := source.DefaultMockProvider()

	fmt.Println("== 1. 两名编辑者的本地 mock 草案 ==")
	fmt.Printf("草案 A: editor=%s 段落数=%d\n", draftA.EditorID, len(draftA.Paragraphs))
	fmt.Printf("草案 B: editor=%s 段落数=%d\n\n", draftB.EditorID, len(draftB.Paragraphs))

	result, err := merge.MergeDocuments(ctx, base, draftA, draftB, provider)
	if err != nil {
		return err
	}

	fmt.Println("== 2. 并发逐段三路合并结果 ==")
	printMerge(result)

	fmt.Println("\n== 3. 通过接口读取双方来源页 ==")
	printSourcePages(result)

	store, err := version.NewStore(dataDir)
	if err != nil {
		return err
	}
	preResolve, err := store.SaveMerge(result, owner, "自动合并完成、冲突待裁决的中间版本")
	if err != nil {
		return err
	}
	fmt.Printf("\n== 4. 自动合并结果先落一版 JSON ==\n版本: %s 待裁决: %v\n",
		preResolve.VersionID, preResolve.ConflictIDs)

	for _, paragraphID := range append([]string(nil), result.ConflictIDs...) {
		accepted := content.EditorA
		if paragraphID == "p2" {
			accepted = content.EditorB
		}
		resolved, err := merge.ResolveConflict(result, paragraphID, accepted, owner)
		if err != nil {
			return err
		}
		fmt.Printf("\n== 4. 冲突裁决: %s 接受 %s 的文本（负责人 %s）==\n",
			paragraphID, accepted, owner)
		fmt.Printf("文本: %s\n", resolved.Text)
		fmt.Printf("双侧引用保留: %d 条 -> %s\n",
			len(resolved.Citations), citationIDs(resolved.Citations))
		fmt.Printf("来源链: %v\n", resolved.Sources)
	}

	snapshot, err := store.SaveMerge(result, owner, "冲突裁决完成后的正式合并版本")
	if err != nil {
		return err
	}
	fmt.Printf("\n== 5. 裁决后的合并结果写入新版本 JSON ==\n版本: %s 负责人: %s 目录: %s\n",
		snapshot.VersionID, snapshot.Owner, dataDir)

	target, record, err := store.RollbackParagraph(
		snapshot.VersionID, preResolve.VersionID, "p1", owner,
		"演示逐段回退：仅把 p1 恢复到裁决前版本的状态",
	)
	if err != nil {
		return err
	}
	fmt.Printf("\n== 6. 逐段回退生成新版本 JSON ==\n新版本: %s 父版本: %s 回退记录: %s\n",
		target.VersionID, target.ParentID, record.RollbackID)
	printRollbackSummary(store)
	return nil
}

func printMerge(result *merge.Result) {
	for _, paragraph := range result.Paragraphs {
		marker := " "
		if paragraph.Conflict != nil {
			marker = "!"
		}
		fmt.Printf("[%s] %s %-17s src=%v cites=%v\n",
			marker, paragraph.ID, paragraph.Status, paragraph.Sources,
			citationIDs(paragraph.Citations))
		if paragraph.Conflict != nil {
			fmt.Printf("      冲突(%s 相似度=%.2f): %s\n",
				paragraph.Conflict.Kind,
				paragraph.Conflict.SemanticScore,
				paragraph.Conflict.Message)
		}
	}
	fmt.Printf("待裁决冲突段落: %v\n", result.ConflictIDs)
}

func printSourcePages(result *merge.Result) {
	for sourceID, page := range result.SourcePages {
		fmt.Printf("%s -> %s (%s)\n", sourceID, page.Title, page.URL)
	}
}

func printRollbackSummary(store *version.Store) {
	records, err := store.ListRollbacks()
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取回退记录失败: %v\n", err)
		return
	}
	for _, record := range records {
		fmt.Printf("回退 %s: 段落 %s 由 %s 操作，新版本 %s\n",
			record.RollbackID, record.ParagraphID, record.Owner, record.NewVersionID)
	}
	ids, _ := store.ListVersions()
	fmt.Printf("已持久化版本: %v\n", ids)
}

func citationIDs(citations []content.Citation) []string {
	ids := make([]string, 0, len(citations))
	for _, citation := range citations {
		ids = append(ids, citation.CitationID)
	}
	return ids
}
