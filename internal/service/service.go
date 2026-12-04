package service

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"reviewqueue/internal/domain"
	"reviewqueue/internal/mock"
	"reviewqueue/internal/store"
)

var (
	ErrItemNotFound  = errors.New("queue item not found")
	ErrItemProcessed = errors.New("queue item already processed")
	ErrInvalidAction = errors.New("invalid review action")
)

// ReviewInput 是审核人提交的处理请求。
type ReviewInput struct {
	ItemID     string
	Action     string
	ReviewedBy string
	Note       string
}

// Repository 提供种子数据读取。
type Repository struct {
	Changes []domain.ChangeEvent
	Answers []domain.HistoricalAnswer
}

// Service 承载复核队列的全部业务逻辑。
type Service struct {
	store     *store.Store
	mock      *mock.Provider
	processMu sync.Mutex
}

func New(st *store.Store, provider *mock.Provider) *Service {
	return &Service{store: st, mock: provider}
}

// newID 生成短随机标识。
func newID(prefix string) string {
	raw := make([]byte, 6)
	if _, err := rand.Read(raw); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(raw)
}

// LoadRepository 从 seed 目录读取变化与历史回答。
func LoadRepository(seedDir string) (*Repository, error) {
	var changes []domain.ChangeEvent
	if err := store.ReadJSON(seedDir+"/changes.json", &changes); err != nil {
		return nil, fmt.Errorf("load changes: %w", err)
	}
	var answers []domain.HistoricalAnswer
	if err := store.ReadJSON(seedDir+"/answers.json", &answers); err != nil {
		return nil, fmt.Errorf("load answers: %w", err)
	}
	return &Repository{Changes: changes, Answers: answers}, nil
}

// BuildQueue 把引用同一变化的多个回答合并为同一条队列条目。
func BuildQueue(repo *Repository) []domain.QueueItem {
	changeAnswers := make(map[string][]string)
	changeOrder := make([]string, 0)
	for _, answer := range repo.Answers {
		for _, changeID := range answer.ChangeIDs {
			if _, seen := changeAnswers[changeID]; !seen {
				changeOrder = append(changeOrder, changeID)
			}
			changeAnswers[changeID] = append(changeAnswers[changeID], answer.AnswerID)
		}
	}

	knownChanges := make(map[string]bool)
	for _, change := range repo.Changes {
		knownChanges[change.ID] = true
	}

	items := make([]domain.QueueItem, 0, len(changeOrder))
	for idx, changeID := range changeOrder {
		if !knownChanges[changeID] {
			continue
		}
		answerIDs := changeAnswers[changeID]
		sort.Strings(answerIDs)
		items = append(items, domain.QueueItem{
			ItemID:    fmt.Sprintf("item-%03d", idx+1),
			ChangeID:  changeID,
			AnswerIDs: answerIDs,
			Status:    domain.StatusPending,
		})
	}
	return items
}

// InitQueue 首次运行时由种子数据构建并落盘队列；已存在则直接读取。
func (s *Service) InitQueue(repo *Repository) ([]domain.QueueItem, error) {
	items, err := s.store.LoadQueue()
	if err == nil {
		return items, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	items = BuildQueue(repo)
	if err := s.store.SaveQueue(items); err != nil {
		return nil, err
	}
	return items, nil
}

// ListQueue 返回当前队列。
func (s *Service) ListQueue() ([]domain.QueueItem, error) {
	return s.store.LoadQueue()
}

// GetItem 按 ID 查找队列条目。
func (s *Service) GetItem(itemID string) (*domain.QueueItem, []domain.QueueItem, error) {
	items, err := s.store.LoadQueue()
	if err != nil {
		return nil, nil, err
	}
	for i := range items {
		if items[i].ItemID == itemID {
			return &items[i], items, nil
		}
	}
	return nil, nil, ErrItemNotFound
}

// FindChange 返回某次变化（含失效原因与受影响句子）。
func (s *Service) FindChange(repo *Repository, changeID string) (*domain.ChangeEvent, error) {
	for i := range repo.Changes {
		if repo.Changes[i].ID == changeID {
			return &repo.Changes[i], nil
		}
	}
	return nil, ErrItemNotFound
}

// FindAnswers 返回条目涉及的历史回答。
func (s *Service) FindAnswers(repo *Repository, answerIDs []string) []domain.HistoricalAnswer {
	wanted := make(map[string]bool, len(answerIDs))
	for _, id := range answerIDs {
		wanted[id] = true
	}
	result := make([]domain.HistoricalAnswer, 0, len(answerIDs))
	for _, answer := range repo.Answers {
		if wanted[answer.AnswerID] {
			result = append(result, answer)
		}
	}
	return result
}
