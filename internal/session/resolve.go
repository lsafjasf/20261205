package session

import (
	"strings"
	"time"
)

// ApplyResolution mutates sess so that the human's choice on the conflict
// page takes effect. Remote decisions overwrite the provisional local value;
// local decisions keep what the merge already wrote.
func ApplyResolution(sess *Session, conflict *Conflict, resolution Resolution, now time.Time) {
	if resolution != ResolutionRemote && resolution != ResolutionLocal {
		return
	}
	if resolution == ResolutionLocal {
		return
	}
	switch conflict.Kind {
	case ConflictParagraph:
		applyParagraphResolution(sess, conflict, now)
	case ConflictModelVersion:
		sess.ModelVersion = conflict.RemoteValue
	case ConflictAttachment:
		applyAttachmentResolution(sess, conflict)
	case ConflictToolStatus:
		applyToolStatusResolution(sess, conflict, now)
	case ConflictToolEffect:
		applyToolEffectResolution(sess, conflict)
	}
}

func applyParagraphResolution(sess *Session, conflict *Conflict, now time.Time) {
	parts := strings.Split(conflict.EntityPath, "/")
	if len(parts) != 4 || parts[0] != "message" || parts[2] != "paragraph" {
		return
	}
	messageID, paragraphID := parts[1], parts[3]
	for mi := range sess.Messages {
		if sess.Messages[mi].ID != messageID {
			continue
		}
		for pi := range sess.Messages[mi].Paragraphs {
			p := &sess.Messages[mi].Paragraphs[pi]
			if p.ID != paragraphID {
				continue
			}
			if conflict.RemoteValue == "deleted:" {
				p.Deleted = true
				p.Text = ""
			} else {
				p.Deleted = false
				p.Text = strings.TrimPrefix(conflict.RemoteValue, "text:")
			}
			p.UpdatedAt = now
		}
		sess.Messages[mi].UpdatedAt = now
	}
}

func applyAttachmentResolution(sess *Session, conflict *Conflict) {
	parts := strings.Split(conflict.EntityPath, "/")
	if len(parts) != 2 || parts[0] != "attachment" {
		return
	}
	for i := range sess.Attachments {
		if sess.Attachments[i].ID == parts[1] {
			sess.Attachments[i].StorageURI = conflict.RemoteValue
		}
	}
}

func applyToolStatusResolution(sess *Session, conflict *Conflict, now time.Time) {
	parts := strings.Split(conflict.EntityPath, "/")
	if len(parts) != 3 || parts[0] != "tool" || parts[2] != "status" {
		return
	}
	for i := range sess.ToolSteps {
		if sess.ToolSteps[i].ID == parts[1] {
			sess.ToolSteps[i].Status = conflict.RemoteValue
			sess.ToolSteps[i].UpdatedAt = now
		}
	}
}

func applyToolEffectResolution(sess *Session, conflict *Conflict) {
	parts := strings.Split(conflict.EntityPath, "/")
	if len(parts) != 4 || parts[0] != "tool" || parts[2] != "effect" {
		return
	}
	toolID, effectID := parts[1], parts[3]
	for ti := range sess.ToolSteps {
		step := &sess.ToolSteps[ti]
		if step.ID != toolID {
			continue
		}
		for ei := range step.Effects {
			if step.Effects[ei].ID == effectID {
				step.Effects[ei].Fingerprint = conflict.RemoteValue
			}
		}
	}
}
