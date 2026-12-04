package service

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"retirementcalendar/internal/domain"
	"retirementcalendar/internal/probe"
	"retirementcalendar/internal/store"
)

type Service struct {
	mu     sync.Mutex
	store  *store.Store
	prober probe.Prober
	now    func() time.Time
	state  domain.State
}

func New(st *store.Store, prober probe.Prober) (*Service, error) {
	return NewWithClock(st, prober, time.Now)
}

func NewWithClock(st *store.Store, prober probe.Prober, now func() time.Time) (*Service, error) {
	if now == nil {
		now = time.Now
	}
	state, err := st.LoadState()
	if err != nil {
		return nil, err
	}
	service := &Service{store: st, prober: prober, now: now, state: state}
	if len(state.Models) == 0 && len(state.Dependencies) == 0 && len(state.Batches) == 0 {
		seed := seedState(now().UTC())
		if err := st.SaveState(seed); err != nil {
			return nil, err
		}
		service.state = seed
	}
	return service, nil
}

func (s *Service) State() domain.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneState(s.state)
}

func (s *Service) Model(id string) (domain.Model, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.findModel(s.state, id)
}

// ModelForProbe reads the last persisted state without taking the service
// mutex. The local mock lives on the same server, so this avoids a lock cycle
// when a migration holds the lock while probing the mock endpoint.
func (s *Service) ModelForProbe(id string) (domain.Model, bool) {
	state, err := s.store.LoadState()
	if err != nil {
		return domain.Model{}, false
	}
	for _, model := range state.Models {
		if model.ID == id {
			return model, true
		}
	}
	return domain.Model{}, false
}

func (s *Service) Snapshot(file string) ([]byte, error) {
	return s.store.ReadSnapshot(file)
}

func (s *Service) SnapshotByID(id string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ref := range s.state.SnapshotIndex {
		if ref.ID == id {
			return s.store.ReadSnapshot(ref.File)
		}
	}
	return nil, fmt.Errorf("快照 %q 不存在", id)
}

func (s *Service) NextID(prefix string) string {
	return newID(prefix)
}

func (s *Service) mutate(fn func(*domain.State) error) error {
	next := cloneState(s.state)
	if err := fn(&next); err != nil {
		return err
	}
	next.UpdatedAt = s.now().UTC()
	if err := s.store.SaveState(next); err != nil {
		return err
	}
	s.state = next
	return nil
}

func (s *Service) writeSnapshot(state *domain.State, kind, subject string, before, after any, metadata map[string]string) (domain.SnapshotRef, error) {
	ref, err := s.store.WriteSnapshot(kind, subject, before, after, metadata)
	if err != nil {
		return domain.SnapshotRef{}, err
	}
	state.SnapshotIndex = append(state.SnapshotIndex, ref)
	return ref, nil
}

func (s *Service) findModel(state domain.State, id string) (domain.Model, bool) {
	for _, model := range state.Models {
		if model.ID == id {
			return model, true
		}
	}
	return domain.Model{}, false
}

func (s *Service) findDependency(state domain.State, id string) (domain.Dependency, bool) {
	for _, dependency := range state.Dependencies {
		if dependency.ID == id {
			return dependency, true
		}
	}
	return domain.Dependency{}, false
}

func (s *Service) findBatch(state domain.State, id string) (domain.Batch, bool) {
	for _, batch := range state.Batches {
		if batch.ID == id {
			return batch, true
		}
	}
	return domain.Batch{}, false
}

func cloneState(input domain.State) domain.State {
	data, err := json.Marshal(input)
	if err != nil {
		return input
	}
	var output domain.State
	if err := json.Unmarshal(data, &output); err != nil {
		return input
	}
	return output
}

func newID(prefix string) string {
	bytes := make([]byte, 6)
	if _, err := rand.Read(bytes); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(bytes)
}

func sortModels(models []domain.Model) {
	sort.Slice(models, func(i, j int) bool {
		if models[i].RetirementDate == models[j].RetirementDate {
			return models[i].Name < models[j].Name
		}
		return models[i].RetirementDate < models[j].RetirementDate
	})
}

func normalizeModel(model domain.Model, now time.Time) domain.Model {
	model.ID = strings.TrimSpace(model.ID)
	model.Name = strings.TrimSpace(model.Name)
	model.Provider = strings.TrimSpace(model.Provider)
	model.Family = strings.TrimSpace(model.Family)
	model.RetirementDate = strings.TrimSpace(model.RetirementDate)
	model.Status = strings.ToLower(strings.TrimSpace(model.Status))
	if model.Status == "" {
		model.Status = domain.ModelActive
	}
	model.Capabilities = domain.UniqueCapabilities(model.Capabilities)
	if model.CreatedAt.IsZero() {
		model.CreatedAt = now
	}
	model.UpdatedAt = now
	return model
}

func normalizeDependency(dependency domain.Dependency, now time.Time) domain.Dependency {
	dependency.ID = strings.TrimSpace(dependency.ID)
	dependency.Name = strings.TrimSpace(dependency.Name)
	dependency.Description = strings.TrimSpace(dependency.Description)
	dependency.ModelID = strings.TrimSpace(dependency.ModelID)
	dependency.TargetModelID = strings.TrimSpace(dependency.TargetModelID)
	if kind, err := domain.NormalizeKind(dependency.Kind); err == nil {
		dependency.Kind = kind
	}
	dependency.RequiredCapabilities = domain.UniqueCapabilities(dependency.RequiredCapabilities)
	if dependency.MigrationState == "" {
		dependency.MigrationState = domain.MigrationUnmigrated
	}
	if dependency.CreatedAt.IsZero() {
		dependency.CreatedAt = now
	}
	dependency.UpdatedAt = now
	return dependency
}
