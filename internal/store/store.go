package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"costattribution/internal/budget"
	"costattribution/internal/domain"
	"costattribution/internal/pricing"
	"costattribution/internal/report"
	"costattribution/internal/rules"
)

const (
	PricesFile      = "prices.json"
	BudgetsFile     = "budgets.json"
	RulesFile       = "rules.json"
	AdjustmentsFile = "adjustments.json"
	EventsFile      = "events.json"
	StateFile       = "state.json"
)

type Store struct {
	Dir string
}

type Data struct {
	Events      domain.EventsArchive
	Prices      domain.PriceCatalog
	Budgets     domain.BudgetArchive
	Rules       domain.RuleArchive
	Adjustments domain.AdjustmentArchive
}

func New(dir string) Store {
	return Store{Dir: dir}
}

func (s Store) Load() (*Data, error) {
	data := &Data{}
	if err := s.loadJSON(PricesFile, &data.Prices); err != nil {
		return nil, err
	}
	if err := s.loadJSON(BudgetsFile, &data.Budgets); err != nil {
		return nil, err
	}
	if err := s.loadJSON(RulesFile, &data.Rules); err != nil {
		return nil, err
	}
	if err := s.loadJSON(AdjustmentsFile, &data.Adjustments); err != nil {
		return nil, err
	}
	if err := s.loadJSON(EventsFile, &data.Events); err != nil {
		return nil, err
	}
	if err := domain.ValidatePriceCatalog(data.Prices); err != nil {
		return nil, fmt.Errorf("prices: %w", err)
	}
	if err := domain.ValidateBudgets(data.Budgets.Budgets); err != nil {
		return nil, fmt.Errorf("budgets: %w", err)
	}
	if err := domain.ValidateRules(data.Rules.Rules); err != nil {
		return nil, fmt.Errorf("rules: %w", err)
	}
	if err := domain.ValidateAdjustments(data.Adjustments.Adjustments); err != nil {
		return nil, fmt.Errorf("adjustments: %w", err)
	}
	if err := domain.ValidateEvents(data.Events.Events); err != nil {
		return nil, fmt.Errorf("events: %w", err)
	}
	if len(data.Events.Events) == 0 {
		return nil, fmt.Errorf("events.json contains no events; ingest call/tool samples from the local mock first")
	}
	domain.SortEvents(data.Events.Events)
	return data, nil
}

func (s Store) Inputs(asOf time.Time) (*Data, report.Inputs, error) {
	data, err := s.Load()
	if err != nil {
		return nil, report.Inputs{}, err
	}
	priceCatalog, err := pricing.New(data.Prices)
	if err != nil {
		return nil, report.Inputs{}, err
	}
	budgetResolver, err := budget.New(data.Budgets.Budgets)
	if err != nil {
		return nil, report.Inputs{}, err
	}
	ruleResolver, err := rules.New(data.Rules.Rules)
	if err != nil {
		return nil, report.Inputs{}, err
	}
	return data, report.Inputs{
		Events:      data.Events.Events,
		Prices:      priceCatalog,
		Budgets:     budgetResolver,
		Rules:       ruleResolver,
		Adjustments: data.Adjustments.Adjustments,
		AsOf:        asOf.UTC(),
	}, nil
}

func (s Store) loadJSON(name string, target any) error {
	path := filepath.Join(s.Dir, name)
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

func (s Store) SaveEvents(archive domain.EventsArchive) error {
	if err := domain.ValidateEvents(archive.Events); err != nil {
		return err
	}
	domain.SortEvents(archive.Events)
	if archive.SchemaVersion == 0 {
		archive.SchemaVersion = 1
	}
	if archive.FetchedAt.IsZero() {
		archive.FetchedAt = time.Now().UTC()
	}
	return WriteJSON(filepath.Join(s.Dir, EventsFile), archive)
}

func (s Store) StatePath() string {
	return filepath.Join(s.Dir, StateFile)
}

func WriteJSON(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func (s Store) ArchiveIndex() ([]string, error) {
	var names []string
	for _, name := range []string{PricesFile, BudgetsFile, RulesFile, AdjustmentsFile, EventsFile} {
		if _, err := os.Stat(filepath.Join(s.Dir, name)); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("missing archive %s", name)
			}
			return nil, err
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}
