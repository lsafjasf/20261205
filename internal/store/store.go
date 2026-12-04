package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"reviewqueue/internal/domain"
)

var ErrNotFound = errors.New("record not found")

// Store 负责把复核过程中的全部数据以 JSON 文件落盘。
type Store struct {
	root string
	mu   sync.Mutex
}

func New(root string) *Store {
	return &Store{root: root}
}

func (s *Store) Root() string { return s.root }

func (s *Store) SeedDir() string    { return filepath.Join(s.root, "seed") }
func (s *Store) StateDir() string   { return filepath.Join(s.root, "state") }
func (s *Store) OutputDir() string  { return filepath.Join(s.root, "output") }
func (s *Store) ConfirmDir() string { return filepath.Join(s.root, "confirmations") }
func (s *Store) ReceiptDir() string { return filepath.Join(s.root, "receipts") }

// EnsureDirs 创建全部工作目录。
func (s *Store) EnsureDirs() error {
	for _, dir := range []string{s.SeedDir(), s.StateDir(), s.OutputDir(),
		filepath.Join(s.OutputDir(), domain.ActionRegenerate),
		filepath.Join(s.OutputDir(), domain.ActionCitationReplace),
		s.ConfirmDir(), s.ReceiptDir()} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create dir %s: %w", dir, err)
		}
	}
	return nil
}

// ReadJSON 读取任意 JSON 文件；文件不存在时返回 ErrNotFound。
func ReadJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrNotFound
		}
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

// WriteJSONAtomic 先写临时文件再 rename，保证同目录下的原子替换。
func WriteJSONAtomic(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func (s *Store) queuePath() string {
	return filepath.Join(s.StateDir(), "queue.json")
}

// LoadQueue 读取队列状态。
func (s *Store) LoadQueue() ([]domain.QueueItem, error) {
	var items []domain.QueueItem
	if err := ReadJSON(s.queuePath(), &items); err != nil {
		return nil, err
	}
	return items, nil
}

// SaveQueue 持久化队列状态。
func (s *Store) SaveQueue(items []domain.QueueItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return WriteJSONAtomic(s.queuePath(), items)
}

// SaveRegenerationResult 保存局部重生成结果，返回相对 store root 的文件路径。
func (s *Store) SaveRegenerationResult(r *domain.RegenerationResult) (string, error) {
	rel := filepath.Join("output", domain.ActionRegenerate, r.ResultID+".json")
	if err := WriteJSONAtomic(filepath.Join(s.root, rel), r); err != nil {
		return "", err
	}
	return rel, nil
}

// SaveCitationReplaceResult 保存引用替换结果，返回相对 store root 的文件路径。
func (s *Store) SaveCitationReplaceResult(r *domain.CitationReplaceResult) (string, error) {
	rel := filepath.Join("output", domain.ActionCitationReplace, r.ResultID+".json")
	if err := WriteJSONAtomic(filepath.Join(s.root, rel), r); err != nil {
		return "", err
	}
	return rel, nil
}

// WriteAnswerConfirmation 把确认结果分别写回每个回答各自的文件。
func (s *Store) WriteAnswerConfirmation(c domain.Confirmation) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	path := filepath.Join(s.ConfirmDir(), c.AnswerID+".json")
	record := domain.AnswerConfirmationRecord{AnswerID: c.AnswerID}
	if err := ReadJSON(path, &record); err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	record.AnswerID = c.AnswerID
	record.Latest = &c
	record.History = append(record.History, c)
	return WriteJSONAtomic(path, &record)
}

// LoadAnswerConfirmation 读取单个回答的确认写回记录。
func (s *Store) LoadAnswerConfirmation(answerID string) (*domain.AnswerConfirmationRecord, error) {
	var record domain.AnswerConfirmationRecord
	if err := ReadJSON(filepath.Join(s.ConfirmDir(), answerID+".json"), &record); err != nil {
		return nil, err
	}
	return &record, nil
}

// SaveReceipt 保存处理回执。
func (s *Store) SaveReceipt(r *domain.Receipt) error {
	path := filepath.Join(s.ReceiptDir(), r.ReceiptID+".json")
	return WriteJSONAtomic(path, r)
}

// LoadReceipt 读取处理回执。
func (s *Store) LoadReceipt(receiptID string) (*domain.Receipt, error) {
	var receipt domain.Receipt
	if err := ReadJSON(filepath.Join(s.ReceiptDir(), receiptID+".json"), &receipt); err != nil {
		return nil, err
	}
	return &receipt, nil
}
