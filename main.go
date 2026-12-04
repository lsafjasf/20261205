package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"experiment-split/internal/experiment"
	"experiment-split/internal/httpapi"
	"experiment-split/internal/priority"
	"experiment-split/internal/service"
	"experiment-split/internal/store"
)

func main() {
	dataDir := envOr("DATA_DIR", "./data")
	addr := envOr("ADDR", ":8080")

	jsonStore, err := store.NewJSONStore(dataDir)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}
	seedExperiments(jsonStore)

	// 本地 mock：为冲突域 rec_algo 显式指定胜者，其余域走优先级规则。
	resolver := priority.NewMockResolver(map[string]string{
		"rec_algo": "exp_rec_v2",
	})
	app := service.New(jsonStore, resolver)

	mux := http.NewServeMux()
	httpapi.NewHandler(app, jsonStore).Register(mux)

	log.Printf("experiment service listening on %s (data dir: %s)", addr, dataDir)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("http server: %v", err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// seedExperiments 注入本地 mock 实验定义；已存在的 ID 不覆盖，
// 以便保留运行期对实验状态（如停止）的修改。
func seedExperiments(st *store.JSONStore) {
	now := time.Now()
	seeds := []experiment.Experiment{
		{
			ID: "exp_rec_v1", Name: "推荐策略 V1", ConflictDomain: "rec_algo",
			Status: experiment.StatusRunning, Priority: 10,
			Groups:    []experiment.Group{{Name: "control", Rollout: 50}, {Name: "treatment", Rollout: 50}},
			StartedAt: now,
		},
		{
			ID: "exp_rec_v2", Name: "推荐策略 V2", ConflictDomain: "rec_algo",
			Status: experiment.StatusRunning, Priority: 20,
			Groups:    []experiment.Group{{Name: "control", Rollout: 90}, {Name: "treatment", Rollout: 10}},
			StartedAt: now,
		},
		{
			ID: "exp_ui_dark", Name: "深色模式 UI", ConflictDomain: "ui_theme",
			Status: experiment.StatusRunning, Priority: 5,
			Groups:    []experiment.Group{{Name: "off", Rollout: 80}, {Name: "dark", Rollout: 20}},
			StartedAt: now,
		},
	}
	for _, seed := range seeds {
		if _, err := st.GetExperiment(seed.ID); err == nil {
			continue
		}
		exp := seed
		if err := st.UpsertExperiment(&exp); err != nil {
			log.Fatalf("seed experiment %s: %v", seed.ID, err)
		}
	}
}
