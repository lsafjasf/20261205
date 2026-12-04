// Package app 负责装配存储、脱敏器、异常引擎与管线。
package app

import (
	"secfeed/internal/anomaly"
	"secfeed/internal/mask"
	"secfeed/internal/pipeline"
	"secfeed/internal/storage"
)

// Bundle 是装配完成的应用依赖集合。
type Bundle struct {
	Store    *storage.Store
	Masker   *mask.Masker
	Anomaly  *anomaly.Engine
	Pipeline *pipeline.Pipeline
}

// Bootstrap 打开数据目录、加载盐值与 mock 规则并组装管线。
func Bootstrap(dataDir string) (*Bundle, error) {
	store, err := storage.Open(dataDir)
	if err != nil {
		return nil, err
	}
	salt, err := mask.LoadOrCreateSalt(dataDir)
	if err != nil {
		return nil, err
	}
	masker := mask.New(salt)
	engine, err := anomaly.Load(masker)
	if err != nil {
		return nil, err
	}
	return &Bundle{
		Store:    store,
		Masker:   masker,
		Anomaly:  engine,
		Pipeline: pipeline.New(store, masker, engine),
	}, nil
}
