package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"attachment-shield/internal/model"
)

type Store struct {
	mu            sync.RWMutex
	baseDir       string
	dataPath      string
	quarantineDir string
	document      model.StoreDocument
}

func Open(baseDir string) (*Store, error) {
	absolute, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, err
	}
	store := &Store{
		baseDir:       absolute,
		dataPath:      filepath.Join(absolute, "records.json"),
		quarantineDir: filepath.Join(absolute, "quarantine"),
	}
	if err := os.MkdirAll(store.quarantineDir, 0o700); err != nil {
		return nil, fmt.Errorf("create quarantine directory: %w", err)
	}
	if err := os.Chmod(store.quarantineDir, 0o700); err != nil {
		return nil, fmt.Errorf("secure quarantine directory: %w", err)
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) load() error {
	content, err := os.ReadFile(s.dataPath)
	if errors.Is(err, os.ErrNotExist) {
		s.document = model.StoreDocument{Version: 1, UpdatedAt: time.Now().UTC(), Records: []model.AttachmentRecord{}}
		return s.persistLocked()
	}
	if err != nil {
		return fmt.Errorf("read scan record JSON: %w", err)
	}
	if err := json.Unmarshal(content, &s.document); err != nil {
		return fmt.Errorf("parse scan record JSON: %w", err)
	}
	if s.document.Version == 0 {
		s.document.Version = 1
	}
	if s.document.Records == nil {
		s.document.Records = []model.AttachmentRecord{}
	}
	for index := range s.document.Records {
		record := &s.document.Records[index]
		if record.Review.Status == "" {
			record.Review.Status = model.ReviewNotRequested
		}
		if record.Findings == nil {
			record.Findings = []model.Finding{}
		}
		if record.MockAnalysis.Instructions == nil {
			record.MockAnalysis.Instructions = []model.InstructionMatch{}
		}
	}
	return nil
}

func (s *Store) Add(record model.AttachmentRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.document.Records {
		if existing.ID == record.ID {
			return errors.New("attachment record already exists")
		}
	}
	s.document.Records = append(s.document.Records, record)
	previousUpdated := s.document.UpdatedAt
	s.document.UpdatedAt = time.Now().UTC()
	if err := s.persistLocked(); err != nil {
		s.document.Records = s.document.Records[:len(s.document.Records)-1]
		s.document.UpdatedAt = previousUpdated
		return err
	}
	return nil
}

func (s *Store) Get(id string) (model.AttachmentRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, record := range s.document.Records {
		if record.ID == id {
			return cloneRecord(record), true
		}
	}
	return model.AttachmentRecord{}, false
}

func (s *Store) List() []model.AttachmentRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]model.AttachmentRecord, len(s.document.Records))
	for index, record := range s.document.Records {
		result[index] = cloneRecord(record)
	}
	sort.SliceStable(result, func(left, right int) bool {
		return result[left].CreatedAt.After(result[right].CreatedAt)
	})
	return result
}

func (s *Store) Snapshot() model.StoreDocument {
	s.mu.RLock()
	defer s.mu.RUnlock()
	document := model.StoreDocument{
		Version:   s.document.Version,
		UpdatedAt: s.document.UpdatedAt,
		Records:   make([]model.AttachmentRecord, len(s.document.Records)),
	}
	for index, record := range s.document.Records {
		document.Records[index] = cloneRecord(record)
	}
	return document
}

func (s *Store) UpdateReview(id, status, note string, at time.Time) (model.AttachmentRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.document.Records {
		record := &s.document.Records[index]
		if record.ID != id {
			continue
		}
		previousRecord := cloneRecord(*record)
		previousUpdated := s.document.UpdatedAt
		record.Review = model.ReviewState{Status: status, Note: strings.TrimSpace(note)}
		if status == model.ReviewRequested || status == model.ReviewApproved || status == model.ReviewRejected {
			requestedAt := at.UTC()
			record.Review.RequestedAt = &requestedAt
		}
		s.document.UpdatedAt = time.Now().UTC()
		if err := s.persistLocked(); err != nil {
			*record = previousRecord
			s.document.UpdatedAt = previousUpdated
			return model.AttachmentRecord{}, err
		}
		return cloneRecord(*record), nil
	}
	return model.AttachmentRecord{}, os.ErrNotExist
}

func (s *Store) SaveQuarantine(id, originalName string, data []byte) (string, string, error) {
	if id == "" {
		return "", "", errors.New("attachment id is required")
	}
	extension := quarantineExtension(originalName)
	fileName := id + extension + ".quarantine"
	relative := filepath.Join("quarantine", fileName)
	absolute := filepath.Join(s.quarantineDir, fileName)
	temp, err := os.CreateTemp(s.quarantineDir, ".upload-*")
	if err != nil {
		return "", "", err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0o600); err != nil {
		temp.Close()
		return "", "", err
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return "", "", err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return "", "", err
	}
	if err := temp.Close(); err != nil {
		return "", "", err
	}
	if err := os.Rename(tempName, absolute); err != nil {
		return "", "", err
	}
	return absolute, relative, nil
}

func quarantineExtension(originalName string) string {
	extension := strings.ToLower(filepath.Ext(originalName))
	if len(extension) < 2 || len(extension) > 16 {
		return ""
	}
	for _, char := range extension[1:] {
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') {
			return ""
		}
	}
	return extension
}

func (s *Store) DataPath() string {
	return s.dataPath
}

func (s *Store) BaseDir() string {
	return s.baseDir
}

func (s *Store) persistLocked() error {
	content, err := json.MarshalIndent(s.document, "", "  ")
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(s.baseDir, ".records-*.json")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0o600); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(content); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write([]byte("\n")); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, s.dataPath)
}

func NewID() (string, error) {
	var buffer [12]byte
	if _, err := rand.Read(buffer[:]); err != nil {
		return "", err
	}
	return "att_" + hex.EncodeToString(buffer[:]), nil
}

func cloneRecord(record model.AttachmentRecord) model.AttachmentRecord {
	result := record
	result.Findings = append([]model.Finding{}, record.Findings...)
	result.MockAnalysis.Instructions = append([]model.InstructionMatch{}, record.MockAnalysis.Instructions...)
	return result
}
