package config

import (
	"os"
	"strconv"
	"time"

	"multimodal-upload/internal/model"
)

// KindConfig holds the size cap and queue settings for one media kind.
type KindConfig struct {
	MaxSize       int64         `json:"maxSize"`
	QueueWorkers  int           `json:"queueWorkers"`
	QueueCapacity int           `json:"queueCapacity"`
	MaxAttempts   int           `json:"maxAttempts"`
	ScanTimeout   time.Duration `json:"-"`
}

// Config is the runtime configuration of the upload service.
type Config struct {
	Addr         string
	DataDir      string
	MaxBodyBytes int64
	Kinds        map[model.MediaKind]KindConfig
}

const mb = 1024 * 1024

// Default returns the built-in configuration, overridable via environment.
func Default() Config {
	cfg := Config{
		Addr:         getenv("UPLOAD_ADDR", ":8080"),
		DataDir:      getenv("UPLOAD_DATA_DIR", "data"),
		MaxBodyBytes: int64(envInt("UPLOAD_MAX_BODY_MB", 100) * mb),
		Kinds: map[model.MediaKind]KindConfig{
			model.KindImage: {
				MaxSize:       int64(envInt("UPLOAD_IMAGE_MAX_MB", 10)) * mb,
				QueueWorkers:  envInt("UPLOAD_IMAGE_WORKERS", 2),
				QueueCapacity: envInt("UPLOAD_IMAGE_QUEUE", 128),
				MaxAttempts:   envInt("UPLOAD_IMAGE_ATTEMPTS", 3),
				ScanTimeout:   time.Duration(envInt("UPLOAD_IMAGE_TIMEOUT_MS", 2000)) * time.Millisecond,
			},
			model.KindAudio: {
				MaxSize:       int64(envInt("UPLOAD_AUDIO_MAX_MB", 30)) * mb,
				QueueWorkers:  envInt("UPLOAD_AUDIO_WORKERS", 2),
				QueueCapacity: envInt("UPLOAD_AUDIO_QUEUE", 128),
				MaxAttempts:   envInt("UPLOAD_AUDIO_ATTEMPTS", 3),
				ScanTimeout:   time.Duration(envInt("UPLOAD_AUDIO_TIMEOUT_MS", 3000)) * time.Millisecond,
			},
			model.KindDocument: {
				MaxSize:       int64(envInt("UPLOAD_DOC_MAX_MB", 20)) * mb,
				QueueWorkers:  envInt("UPLOAD_DOC_WORKERS", 2),
				QueueCapacity: envInt("UPLOAD_DOC_QUEUE", 128),
				MaxAttempts:   envInt("UPLOAD_DOC_ATTEMPTS", 3),
				ScanTimeout:   time.Duration(envInt("UPLOAD_DOC_TIMEOUT_MS", 3000)) * time.Millisecond,
			},
		},
	}
	return cfg
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if value := os.Getenv(key); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			return parsed
		}
	}
	return fallback
}
