package queue

import (
	"context"
	"log/slog"

	"multimodal-upload/internal/config"
	"multimodal-upload/internal/model"
	"multimodal-upload/internal/store"
)

// Manager owns one bounded queue per media kind. Each attachment is
// processed independently, so retrying one never blocks or resets the
// other files in the same batch.
type Manager struct {
	queues map[model.MediaKind]chan *model.Attachment
	files  *store.FileStore
	state  *store.StateStore
	cfg    config.Config
	log    *slog.Logger
}

// NewManager builds the three kind-specific queues.
func NewManager(cfg config.Config, files *store.FileStore, state *store.StateStore, log *slog.Logger) *Manager {
	m := &Manager{
		queues: map[model.MediaKind]chan *model.Attachment{},
		files:  files,
		state:  state,
		cfg:    cfg,
		log:    log,
	}
	for _, kind := range []model.MediaKind{model.KindImage, model.KindAudio, model.KindDocument} {
		kindCfg := cfg.Kinds[kind]
		m.queues[kind] = make(chan *model.Attachment, kindCfg.QueueCapacity)
	}
	return m
}

// Start launches worker goroutines for every queue.
func (m *Manager) Start(ctx context.Context) {
	for _, kind := range []model.MediaKind{model.KindImage, model.KindAudio, model.KindDocument} {
		kindCfg := m.cfg.Kinds[kind]
		forWorker := kind
		for worker := 0; worker < kindCfg.QueueWorkers; worker++ {
			go m.worker(ctx, forWorker, worker)
		}
	}
}

// Enqueue puts one attachment onto its kind-specific queue.
func (m *Manager) Enqueue(att *model.Attachment) error {
	att.Status = model.StatusQueued
	att.Queue = string(att.Kind) + "-queue"
	if err := m.state.Put(att); err != nil {
		return err
	}
	select {
	case m.queues[att.Kind] <- att:
		return nil
	default:
		_, err := m.state.Update(att.ID, func(a *model.Attachment) {
			a.Status = model.StatusFailedRetryable
			a.Retryable = true
			a.ErrorCode = "QUEUE_FULL"
			a.ErrorMsg = "解析队列已满，可稍后重试"
		})
		return err
	}
}
