package content

// Editor identifiers used by the local mock drafts.
const (
	EditorA = "editor-a"
	EditorB = "editor-b"
)

// MockBaseDraft returns the common AI-generated base document both editors
// started from. It is served from the local mock, not a remote service.
func MockBaseDraft() Draft {
	return Draft{
		EditorID:   "ai",
		DocumentID: "doc-1001",
		BaseID:     "v1",
		Paragraphs: []Paragraph{
			{
				ID:   "p1",
				Text: "Go 1.24 的标准库为并发任务提供了成熟的同步原语。",
				Citations: []Citation{
					{CitationID: "c1", SourceID: "src-1", Title: "Go 同步原语文档", URL: "https://example.test/sync", AddedBy: "ai"},
				},
			},
			{
				ID:   "p2",
				Text: "段落级合并可以把冲突范围缩小到具体段落。",
				Citations: []Citation{
					{CitationID: "c2", SourceID: "src-2", Title: "结构化合并实践", URL: "https://example.test/merge", AddedBy: "ai"},
				},
			},
			{ID: "p3", Text: "新版本会保留每一处修改的来源信息。"},
			{ID: "p4", Text: "双方一致认可的段落无需任何人工处理。"},
			{ID: "p5", Text: "逐段回退让负责人可以只撤销单个段落。"},
		},
	}
}

// MockEditorADraft returns editor A's locally edited draft.
func MockEditorADraft() Draft {
	base := MockBaseDraft()
	paragraphs := make([]Paragraph, 0, len(base.Paragraphs))
	for _, p := range base.Paragraphs {
		switch p.ID {
		case "p1":
			p.Text = "Go 1.24 标准库的 sync 与 context 包足以支撑并发段落合并。"
			p.Citations = append(p.Citations, Citation{
				CitationID: "cA1", SourceID: "src-3", Title: "context 包指南", URL: "https://example.test/context", AddedBy: EditorA,
			})
		case "p2":
			p.Text = "段落级三路合并能够把冲突定位到具体的段落编号。"
		case "p3":
			p.Text = "新版本必须保留每一处修改来自哪位编辑者。"
		}
		paragraphs = append(paragraphs, p)
	}
	return Draft{
		EditorID:   EditorA,
		DocumentID: base.DocumentID,
		BaseID:     base.BaseID,
		Paragraphs: paragraphs,
	}
}

// MockEditorBDraft returns editor B's locally edited draft, including a new
// paragraph that only exists on B's side.
func MockEditorBDraft() Draft {
	base := MockBaseDraft()
	paragraphs := make([]Paragraph, 0, len(base.Paragraphs)+1)
	for _, p := range base.Paragraphs {
		switch p.ID {
		case "p1":
			p.Text = "仅靠 Go 1.24 标准库就可以完成并发控制，无需第三方依赖。"
			p.Citations = append(p.Citations, Citation{
				CitationID: "cB1", SourceID: "src-4", Title: "标准库能力清单", URL: "https://example.test/stdlib", AddedBy: EditorB,
			})
		case "p2":
			p.Text = "按段落合并可以显著降低多人同时改稿时的冲突面积。"
		case "p5":
			p.Text = "逐段回退允许合并负责人只撤销某一个段落而不影响全文。"
		}
		paragraphs = append(paragraphs, p)
	}
	paragraphs = append(paragraphs, Paragraph{
		ID:   "p6",
		Text: "新增段落会被自动合并，并记录它的创建者。",
		Citations: []Citation{
			{CitationID: "cB6", SourceID: "src-5", Title: "新增段落审计", URL: "https://example.test/audit", AddedBy: EditorB},
		},
	})
	return Draft{
		EditorID:   EditorB,
		DocumentID: base.DocumentID,
		BaseID:     base.BaseID,
		Paragraphs: paragraphs,
	}
}
