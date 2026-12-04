package session

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

// MergeInput carries the three snapshots needed for a three-way merge:
// the common base the device last synced, the device's local state and the
// current server (remote) state.
type MergeInput struct {
	Base     *Session
	Local    *Session
	Remote   *Session
	DeviceID string
	Now      time.Time
}

// Merge returns the merged session plus every conflict that needs a human
// decision. Diverging edits are never silently overwritten: when both sides
// changed the same entity relative to the base, an unresolved conflict is
// recorded and the local value is kept provisionally.
func Merge(in MergeInput) (*Session, []Conflict) {
	base := in.Base
	if base == nil {
		base = emptySession(in.Local.ID)
	}
	remote := in.Remote
	if remote == nil {
		remote = emptySession(in.Local.ID)
	}

	merged := &Session{
		ID:        in.Local.ID,
		Revision:  remote.Revision + 1,
		UpdatedAt: in.Now,
	}
	var conflicts []Conflict

	merged.Messages = mergeMessages(base, in.Local, remote, in, &conflicts)
	merged.ToolSteps = mergeToolSteps(base, in.Local, remote, in, &conflicts)
	merged.Attachments = mergeAttachments(base, in.Local, remote, in, &conflicts)
	merged.ModelVersion = mergeModelVersion(base, in.Local, remote, in, &conflicts)
	return merged, conflicts
}

func emptySession(id string) *Session {
	return &Session{ID: id}
}

func mergeMessages(base, local, remote *Session, in MergeInput, conflicts *[]Conflict) []Message {
	indexed := make(map[string]Message)
	var order []string
	add := func(m Message, fromLocal bool) {
		if _, ok := indexed[m.ID]; !ok {
			order = append(order, m.ID)
			indexed[m.ID] = m
			return
		}
		existing := indexed[m.ID]
		existing.UpdatedAt = later(existing.UpdatedAt, m.UpdatedAt)
		indexed[m.ID] = existing
	}
	for _, m := range local.Messages {
		add(m, true)
	}
	for _, m := range remote.Messages {
		add(m, false)
	}

	out := make([]Message, 0, len(order))
	for _, id := range order {
		lm, lok := findMessage(local, id)
		rm, rok := findMessage(remote, id)
		switch {
		case lok && !rok:
			out = append(out, lm)
		case !lok && rok:
			out = append(out, rm)
		default:
			bm, _ := findMessage(base, id)
			out = append(out, mergeMessage(bm, lm, rm, in, conflicts))
		}
	}
	return out
}

func mergeMessage(base, local, remote Message, in MergeInput, conflicts *[]Conflict) Message {
	merged := Message{
		ID:        local.ID,
		Role:      firstNonEmpty(local.Role, remote.Role),
		UpdatedAt: later(local.UpdatedAt, remote.UpdatedAt),
	}
	paragraphs := make(map[string]Paragraph)
	var order []string
	collect := func(ps []Paragraph) {
		for _, p := range ps {
			if _, ok := paragraphs[p.ID]; !ok {
				order = append(order, p.ID)
				paragraphs[p.ID] = p
			}
		}
	}
	collect(local.Paragraphs)
	collect(remote.Paragraphs)

	for _, pid := range order {
		lp, lok := findParagraph(local, pid)
		rp, rok := findParagraph(remote, pid)
		bp, _ := findParagraph(base, pid)
		switch {
		case lok && !rok:
			merged.Paragraphs = append(merged.Paragraphs, lp)
		case !lok && rok:
			merged.Paragraphs = append(merged.Paragraphs, rp)
		default:
			if paragraphValue(lp) == paragraphValue(rp) {
				merged.Paragraphs = append(merged.Paragraphs, lp)
				continue
			}
			if paragraphValue(lp) == paragraphValue(bp) {
				merged.Paragraphs = append(merged.Paragraphs, rp)
				continue
			}
			if paragraphValue(rp) == paragraphValue(bp) {
				merged.Paragraphs = append(merged.Paragraphs, lp)
				continue
			}
			merged.Paragraphs = append(merged.Paragraphs, lp)
			*conflicts = append(*conflicts, Conflict{
				ID:          conflictID(in.Local.ID, ConflictParagraph, "message/"+local.ID+"/paragraph/"+pid, paragraphValue(lp), paragraphValue(rp)),
				SessionID:   in.Local.ID,
				Kind:        ConflictParagraph,
				EntityPath:  "message/" + local.ID + "/paragraph/" + pid,
				BaseValue:   paragraphValue(bp),
				LocalValue:  paragraphValue(lp),
				RemoteValue: paragraphValue(rp),
				Resolution:  ResolutionUnresolved,
				DeviceID:    in.DeviceID,
				CreatedAt:   in.Now,
			})
		}
	}
	merged.Deleted = local.Deleted || remote.Deleted
	return merged
}

func paragraphValue(p Paragraph) string {
	if p.Deleted {
		return "deleted:"
	}
	return "text:" + p.Text
}

func conflictID(sessionID string, kind ConflictKind, path, local, remote string) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{sessionID, string(kind), path, local, remote}, "|")))
	return hex.EncodeToString(sum[:12])
}

func findMessage(s *Session, id string) (Message, bool) {
	for _, m := range s.Messages {
		if m.ID == id {
			return m, true
		}
	}
	return Message{}, false
}

func findParagraph(m Message, id string) (Paragraph, bool) {
	for _, p := range m.Paragraphs {
		if p.ID == id {
			return p, true
		}
	}
	return Paragraph{}, false
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
