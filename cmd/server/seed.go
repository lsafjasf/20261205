package main

import (
	"os"
	"path/filepath"
	"time"

	"github.com/lsafjasf/20261205/internal/service"
	"github.com/lsafjasf/20261205/internal/store"
)

const attachmentText = `2026 财年第三季度财报附件（演示用）
第 1 页
本季度全球订阅收入达到 12.4 亿美元，同比增长 15%。
企业客户续约率维持在 96%，数据中心区域扩展至 14 个。
管理层重申全年运营利润率指引，并计划增加研发投入。
备注：本附件为演示证据，更新后内容会生成新版本证据。
`

// seed populates an empty store with a source, attachment, evidence and a
// generated document carrying inline citations.
func seed(st *store.Store) error {
	if len(st.ListSources()) > 0 {
		return nil
	}
	now := time.Now().UTC()

	attPath := filepath.Join("attachments", "att-1.txt")
	if err := os.WriteFile(filepath.Join(st.Dir(), attPath),
		[]byte(attachmentText), 0o644); err != nil {
		return err
	}
	attachment := store.Attachment{
		ID: "att-1", SourceID: "src-1", Name: "q3-earnings.txt",
		MediaType: "text/plain", File: attPath,
	}
	if err := st.PutAttachment(attachment); err != nil {
		return err
	}

	source := store.Source{
		ID: "src-1", Title: "2026 Q3 财报来源", URI: "mock://sources/src-1",
		Version: 1, UpdatedAt: now,
	}
	if err := st.PutSource(source); err != nil {
		return err
	}

	loc1 := store.Locator{AttachmentID: "att-1", Page: 1, Line: 3, CharStart: 0, CharEnd: 38}
	ev1 := store.Evidence{
		SourceID: "src-1", SourceVersion: 1, Locator: loc1,
		Quote:     "本季度全球订阅收入达到 12.4 亿美元，同比增长 15%。",
		CreatedAt: now,
	}
	ev1.ID = service.HashEvidence(ev1)
	ev1.Hash = ev1.ID
	if err := st.PutEvidence(ev1); err != nil {
		return err
	}

	loc2 := store.Locator{AttachmentID: "att-1", Page: 1, Line: 4, CharStart: 0, CharEnd: 30}
	ev2 := store.Evidence{
		SourceID: "src-1", SourceVersion: 1, Locator: loc2,
		Quote:     "企业客户续约率维持在 96%，数据中心区域扩展至 14 个。",
		CreatedAt: now,
	}
	ev2.ID = service.HashEvidence(ev2)
	ev2.Hash = ev2.ID
	if err := st.PutEvidence(ev2); err != nil {
		return err
	}

	doc := store.Document{
		ID: "doc-1", Title: "季度业绩摘要（生成）", CreatedAt: now, UpdatedAt: now,
		Sentences: []store.Sentence{
			{
				ID:   "sen-1",
				Text: "订阅业务保持强劲增长，全球收入同比提升约一成五。",
				Citations: []store.Citation{
					{ID: "cit-1", EvidenceID: ev1.ID, Stale: false},
				},
			},
			{
				ID:   "sen-2",
				Text: "客户留存稳健，基础设施覆盖继续扩大。",
				Citations: []store.Citation{
					{ID: "cit-2", EvidenceID: ev2.ID, Stale: false},
				},
			},
		},
	}
	return st.PutDocument(doc)
}
