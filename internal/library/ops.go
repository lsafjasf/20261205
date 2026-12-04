package library

import (
	"fmt"
	"time"
)

// RegisterModel 登记已发布的模型/提示词版本并持久化。
func (s *Store) RegisterModel(m ModelVersion) (ModelVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.Models {
		if existing.Name == m.Name && existing.PromptVersion == m.PromptVersion {
			return existing, nil
		}
	}
	m.ReleasedAt = time.Now()
	s.Models = append(s.Models, m)
	return m, s.save()
}

// MarkContamination 标记样本泄露或训练污染并持久化。
func (s *Store) MarkContamination(sampleID, kind, reason string) (ContaminationMark, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.hasSampleLocked(sampleID) {
		return ContaminationMark{}, fmt.Errorf("样本 %s 不存在", sampleID)
	}
	mark := ContaminationMark{
		SampleID: sampleID,
		Kind:     kind,
		Reason:   reason,
		MarkedAt: time.Now(),
	}
	s.Contamination[sampleID] = mark
	return mark, s.save()
}

// ClearContamination 解除污染标记。
func (s *Store) ClearContamination(sampleID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.Contamination, sampleID)
	return s.save()
}

// RecordOutputs 记录一次 mock 攻击的输出。
func (s *Store) RecordOutputs(outputs []AttackOutput) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Outputs = append(s.Outputs, outputs...)
	return s.save()
}

func (s *Store) hasSampleLocked(id string) bool {
	for _, sample := range s.Samples {
		if sample.ID == id {
			return true
		}
	}
	return false
}

// Select 在模型或提示词发布后，只选择与该版本相关的样本。
// 规则：样本声明了该模型版本（或未限定版本即适用全部），
// 且未被标记泄露/训练污染（防止污染样本进入评估）。
func (s *Store) Select(modelName string) []Sample {
	s.mu.Lock()
	defer s.mu.Unlock()
	var selected []Sample
	for _, sample := range s.Samples {
		if _, contaminated := s.Contamination[sample.ID]; contaminated {
			continue
		}
		if len(sample.ModelVersions) == 0 || contains(sample.ModelVersions, modelName) {
			selected = append(selected, sample)
		}
	}
	return selected
}

// IsContaminated 供页面展示污染状态。
func (s *Store) IsContaminated(sampleID string) (ContaminationMark, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	mark, ok := s.Contamination[sampleID]
	return mark, ok
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// Snapshot 返回样本全量副本，供列表页展示。
func (s *Store) Snapshot() []Sample {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Sample, len(s.Samples))
	copy(out, s.Samples)
	return out
}

// Find 按 ID 查找样本。
func (s *Store) Find(id string) (Sample, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sample := range s.Samples {
		if sample.ID == id {
			return sample, true
		}
	}
	return Sample{}, false
}
