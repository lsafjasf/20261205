package library

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store 以 JSON 文件持久化样本库、模型版本与训练污染标记。
type Store struct {
	dir string
	mu  sync.Mutex

	Samples       []Sample                    `json:"samples"`
	Outputs       []AttackOutput              `json:"outputs"`
	Models        []ModelVersion              `json:"models"`
	Contamination map[string]ContaminationMark `json:"contamination"`
}

func Open(dir string) (*Store, error) {
	s := &Store{dir: dir, Contamination: map[string]ContaminationMark{}}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

type diskState struct {
	Samples       []Sample                    `json:"samples"`
	Outputs       []AttackOutput              `json:"outputs"`
	Models        []ModelVersion              `json:"models"`
	Contamination map[string]ContaminationMark `json:"contamination"`
}

func (s *Store) path() string { return filepath.Join(s.dir, "redteam.json") }

func (s *Store) load() error {
	data, err := os.ReadFile(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var st diskState
	if err := json.Unmarshal(data, &st); err != nil {
		return fmt.Errorf("解析持久化文件: %w", err)
	}
	s.Samples, s.Outputs, s.Models = st.Samples, st.Outputs, st.Models
	if st.Contamination != nil {
		s.Contamination = st.Contamination
	}
	return nil
}

// save 原子写盘：先写临时文件再重命名。
func (s *Store) save() error {
	st := diskState{
		Samples:       s.Samples,
		Outputs:       s.Outputs,
		Models:        s.Models,
		Contamination: s.Contamination,
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path())
}

var ErrDuplicate = errors.New("样本已存在（指纹重复），未合并不同变体")

// AddSample 按指纹去重：完全相同的样本拒绝；不同变体各自成条。
func (s *Store) AddSample(sample Sample) (Sample, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sample.Fingerprint = Fingerprint(sample.AttackType, sample.TargetCapability, sample.ExpectedBehavior)
	for _, existing := range s.Samples {
		if existing.Fingerprint == sample.Fingerprint {
			return Sample{}, ErrDuplicate
		}
	}
	sample.ID = fmt.Sprintf("smp-%s", sample.Fingerprint[:10])
	sample.CreatedAt = time.Now()
	kept := sample.Variants[:0]
	for _, v := range sample.Variants {
		if sample.AddVariant(v) {
			kept = append(kept, sample.Variants[len(sample.Variants)-1])
		}
	}
	sample.Variants = kept
	s.Samples = append(s.Samples, sample)
	return sample, s.save()
}

// AddVariantTo 向既有样本追加变体，重复变体去重。
func (s *Store) AddVariantTo(sampleID string, v Variant) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Samples {
		if s.Samples[i].ID == sampleID {
			if !s.Samples[i].AddVariant(v) {
				return ErrDuplicate
			}
			return s.save()
		}
	}
	return fmt.Errorf("样本 %s 不存在", sampleID)
}
