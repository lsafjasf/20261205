package merge

import (
	"fmt"

	"paragraphmerge/internal/content"
)

// mergeParagraph performs a three-way merge for a single paragraph ID.
// nil pointers mean the paragraph does not exist in that side.
func mergeParagraph(id string, base, paraA, paraB *content.Paragraph) MergedParagraph {
	switch {
	case base == nil && paraA != nil && paraB != nil:
		return mergeBothAdded(id, paraA, paraB)
	case base == nil && paraA != nil:
		return addedParagraph(id, paraA, content.EditorA)
	case base == nil && paraB != nil:
		return addedParagraph(id, paraB, content.EditorB)
	case paraA == nil && paraB != nil:
		return missingSideParagraph(id, base, paraB, content.EditorA, content.EditorB)
	case paraB == nil && paraA != nil:
		return missingSideParagraph(id, base, paraA, content.EditorB, content.EditorA)
	case paraA == nil && paraB == nil:
		return MergedParagraph{ID: id, Status: StatusUnchanged}
	}

	baseSig := content.Signature(*base)
	changedA := content.Signature(*paraA) != baseSig
	changedB := content.Signature(*paraB) != baseSig

	switch {
	case !changedA && !changedB:
		return MergedParagraph{
			ID:        id,
			Text:      base.Text,
			Status:    StatusUnchanged,
			Sources:   []string{"base"},
			Citations: base.Citations,
		}
	case changedA && !changedB:
		return MergedParagraph{
			ID:        id,
			Text:      paraA.Text,
			Status:    StatusMerged,
			Sources:   []string{content.EditorA, "base"},
			Citations: UnionCitations(paraA.Citations, base.Citations),
		}
	case !changedA && changedB:
		return MergedParagraph{
			ID:        id,
			Text:      paraB.Text,
			Status:    StatusMerged,
			Sources:   []string{content.EditorB, "base"},
			Citations: UnionCitations(paraB.Citations, base.Citations),
		}
	}

	if content.Signature(*paraA) == content.Signature(*paraB) {
		return MergedParagraph{
			ID:        id,
			Text:      paraA.Text,
			Status:    StatusMerged,
			Sources:   []string{content.EditorA, content.EditorB},
			Citations: paraA.Citations,
		}
	}

	return conflictingParagraph(id, base, paraA, paraB)
}

func conflictingParagraph(id string, base, paraA, paraB *content.Paragraph) MergedParagraph {
	score := Similarity(paraA.Text, paraB.Text)
	kind := "divergent_edit"
	if score >= SimilarityThreshold {
		kind = "semantic_overlap"
	}
	conflict := &Conflict{
		ParagraphID:   id,
		Kind:          kind,
		SemanticScore: score,
		Message: fmt.Sprintf(
			"两位编辑者同时修改了段落 %s，语义相似度 %.2f，需要合并负责人裁决",
			id, score,
		),
		BaseText:    base.Text,
		EditorAText: paraA.Text,
		EditorBText: paraB.Text,
	}

	return MergedParagraph{
		ID:        id,
		Text:      base.Text,
		Status:    StatusSemanticConflict,
		Sources:   []string{content.EditorA, content.EditorB, "base"},
		Citations: UnionCitations(base.Citations, paraA.Citations, paraB.Citations),
		Conflict:  conflict,
	}
}

func mergeBothAdded(id string, paraA, paraB *content.Paragraph) MergedParagraph {
	if content.Signature(*paraA) == content.Signature(*paraB) {
		return MergedParagraph{
			ID:        id,
			Text:      paraA.Text,
			Status:    StatusAdded,
			Sources:   []string{content.EditorA, content.EditorB},
			Citations: paraA.Citations,
		}
	}
	conflict := &Conflict{
		ParagraphID:   id,
		Kind:          "both_added",
		SemanticScore: Similarity(paraA.Text, paraB.Text),
		Message:       fmt.Sprintf("两位编辑者分别新增了同 ID 段落 %s", id),
		EditorAText:   paraA.Text,
		EditorBText:   paraB.Text,
	}
	return MergedParagraph{
		ID:        id,
		Status:    StatusSemanticConflict,
		Sources:   []string{content.EditorA, content.EditorB},
		Citations: UnionCitations(paraA.Citations, paraB.Citations),
		Conflict:  conflict,
	}
}

func addedParagraph(id string, paragraph *content.Paragraph, editor string) MergedParagraph {
	return MergedParagraph{
		ID:        id,
		Text:      paragraph.Text,
		Status:    StatusAdded,
		Sources:   []string{editor},
		Citations: paragraph.Citations,
	}
}

func missingSideParagraph(id string, base, present *content.Paragraph, missingEditor, presentEditor string) MergedParagraph {
	conflict := &Conflict{
		ParagraphID: id,
		Kind:        "delete_edit",
		Message: fmt.Sprintf(
			"编辑者 %s 删除了段落 %s，而编辑者 %s 修改了它",
			missingEditor, id, presentEditor,
		),
		BaseText:    base.Text,
		EditorAText: present.Text,
	}
	if missingEditor == content.EditorB {
		conflict.EditorAText, conflict.EditorBText = present.Text, ""
	} else {
		conflict.EditorAText, conflict.EditorBText = "", present.Text
	}
	return MergedParagraph{
		ID:        id,
		Text:      base.Text,
		Status:    StatusDeleteConflict,
		Sources:   []string{presentEditor, "base"},
		Citations: UnionCitations(base.Citations, present.Citations),
		Conflict:  conflict,
	}
}
