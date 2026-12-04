package session

func mergeToolSteps(base, local, remote *Session, in MergeInput, conflicts *[]Conflict) []ToolStep {
	indexed := make(map[string]ToolStep)
	var order []string
	collect := func(steps []ToolStep) {
		for _, step := range steps {
			if _, ok := indexed[step.ID]; !ok {
				order = append(order, step.ID)
				indexed[step.ID] = step
			}
		}
	}
	collect(local.ToolSteps)
	collect(remote.ToolSteps)

	out := make([]ToolStep, 0, len(order))
	for _, id := range order {
		ls, lok := findToolStep(local, id)
		rs, rok := findToolStep(remote, id)
		switch {
		case lok && !rok:
			out = append(out, ls)
			continue
		case !lok && rok:
			out = append(out, rs)
			continue
		}
		bs, _ := findToolStep(base, id)
		merged := ToolStep{ID: id, Tool: firstNonEmpty(ls.Tool, rs.Tool), Input: firstNonEmpty(ls.Input, rs.Input)}
		merged.UpdatedAt = later(ls.UpdatedAt, rs.UpdatedAt)

		switch {
		case ls.Status == rs.Status:
			merged.Status = ls.Status
		case ls.Status == bs.Status:
			merged.Status = rs.Status
		case rs.Status == bs.Status:
			merged.Status = ls.Status
		default:
			// Both devices transitioned the same unfinished step in
			// different directions: keep local and ask for a decision.
			merged.Status = ls.Status
			*conflicts = append(*conflicts, Conflict{
				ID:          conflictID(in.Local.ID, ConflictToolStatus, "tool/"+id+"/status", ls.Status, rs.Status),
				SessionID:   in.Local.ID,
				Kind:        ConflictToolStatus,
				EntityPath:  "tool/" + id + "/status",
				BaseValue:   bs.Status,
				LocalValue:  ls.Status,
				RemoteValue: rs.Status,
				Resolution:  ResolutionUnresolved,
				DeviceID:    in.DeviceID,
				CreatedAt:   in.Now,
			})
		}

		merged.Effects = mergeSideEffects(id, bs, ls, rs, in, conflicts)
		out = append(out, merged)
	}
	return out
}

func mergeSideEffects(toolID string, base, local, remote ToolStep, in MergeInput, conflicts *[]Conflict) []SideEffect {
	byID := make(map[string]SideEffect)
	var order []string
	collect := func(effects []SideEffect) {
		for _, effect := range effects {
			if _, ok := byID[effect.ID]; !ok {
				order = append(order, effect.ID)
				byID[effect.ID] = effect
			}
		}
	}
	collect(base.Effects)
	collect(local.Effects)
	collect(remote.Effects)

	out := make([]SideEffect, 0, len(order))
	for _, id := range order {
		le, lok := findEffect(local, id)
		re, rok := findEffect(remote, id)
		switch {
		case lok && !rok:
			out = append(out, le)
		case !lok && rok:
			out = append(out, re)
		case lok && rok:
			if le.Fingerprint != re.Fingerprint {
				// Same idempotency key, different observable outcome:
				// the tool side effect cannot be auto-unioned.
				*conflicts = append(*conflicts, Conflict{
					ID:          conflictID(in.Local.ID, ConflictToolEffect, "tool/"+toolID+"/effect/"+id, le.Fingerprint, re.Fingerprint),
					SessionID:   in.Local.ID,
					Kind:        ConflictToolEffect,
					EntityPath:  "tool/" + toolID + "/effect/" + id,
					LocalValue:  le.Fingerprint,
					RemoteValue: re.Fingerprint,
					Resolution:  ResolutionUnresolved,
					DeviceID:    in.DeviceID,
					CreatedAt:   in.Now,
				})
			}
			if lok {
				out = append(out, le)
			}
		default:
			out = append(out, byID[id])
		}
	}
	return out
}

func mergeAttachments(base, local, remote *Session, in MergeInput, conflicts *[]Conflict) []AttachmentRef {
	byID := make(map[string]AttachmentRef)
	var order []string
	collect := func(refs []AttachmentRef) {
		for _, ref := range refs {
			if _, ok := byID[ref.ID]; !ok {
				order = append(order, ref.ID)
				byID[ref.ID] = ref
			}
		}
	}
	collect(local.Attachments)
	collect(remote.Attachments)

	out := make([]AttachmentRef, 0, len(order))
	for _, id := range order {
		lr, lok := findAttachment(local, id)
		rr, rok := findAttachment(remote, id)
		switch {
		case lok && !rok:
			out = append(out, lr)
		case !lok && rok:
			out = append(out, rr)
		case lok && rok:
			if lr.StorageURI == rr.StorageURI || lr.StorageURI == "" || rr.StorageURI == "" {
				picked := lr
				if picked.StorageURI == "" {
					picked = rr
				}
				picked.UpdatedAt = later(lr.UpdatedAt, rr.UpdatedAt)
				out = append(out, picked)
				continue
			}
			out = append(out, lr)
			*conflicts = append(*conflicts, Conflict{
				ID:          conflictID(in.Local.ID, ConflictAttachment, "attachment/"+id, lr.StorageURI, rr.StorageURI),
				SessionID:   in.Local.ID,
				Kind:        ConflictAttachment,
				EntityPath:  "attachment/" + id,
				LocalValue:  lr.StorageURI,
				RemoteValue: rr.StorageURI,
				Resolution:  ResolutionUnresolved,
				DeviceID:    in.DeviceID,
				CreatedAt:   in.Now,
			})
		}
	}
	return out
}

func mergeModelVersion(base, local, remote *Session, in MergeInput, conflicts *[]Conflict) string {
	switch {
	case local.ModelVersion == remote.ModelVersion:
		return local.ModelVersion
	case local.ModelVersion == base.ModelVersion:
		return remote.ModelVersion
	case remote.ModelVersion == base.ModelVersion:
		return local.ModelVersion
	default:
		*conflicts = append(*conflicts, Conflict{
			ID:          conflictID(in.Local.ID, ConflictModelVersion, "modelVersion", local.ModelVersion, remote.ModelVersion),
			SessionID:   in.Local.ID,
			Kind:        ConflictModelVersion,
			EntityPath:  "modelVersion",
			BaseValue:   base.ModelVersion,
			LocalValue:  local.ModelVersion,
			RemoteValue: remote.ModelVersion,
			Resolution:  ResolutionUnresolved,
			DeviceID:    in.DeviceID,
			CreatedAt:   in.Now,
		})
		return local.ModelVersion
	}
}

func findToolStep(s *Session, id string) (ToolStep, bool) {
	for _, step := range s.ToolSteps {
		if step.ID == id {
			return step, true
		}
	}
	return ToolStep{}, false
}

func findEffect(step ToolStep, id string) (SideEffect, bool) {
	for _, effect := range step.Effects {
		if effect.ID == id {
			return effect, true
		}
	}
	return SideEffect{}, false
}

func findAttachment(s *Session, id string) (AttachmentRef, bool) {
	for _, ref := range s.Attachments {
		if ref.ID == id {
			return ref, true
		}
	}
	return AttachmentRef{}, false
}
