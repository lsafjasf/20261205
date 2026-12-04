package main

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"time"

	"capacityplanner/internal/domain"
)

const samplesFile = "samples.json"
const planFile = "plan.json"
const pageFile = "planning.html"

type commonFlags struct {
	dir     string
	seed    uint64
	buckets int
	horizon int
	period  int
	rpm     float64
	tpm     float64
	concur  float64
}

func bindCommon(fs *flag.FlagSet) *commonFlags {
	c := &commonFlags{}
	fs.StringVar(&c.dir, "dir", "data", "数据目录")
	fs.Uint64Var(&c.seed, "seed", 42, "mock 随机种子")
	fs.IntVar(&c.buckets, "buckets", 336, "历史时间桶数量")
	fs.IntVar(&c.horizon, "horizon", 48, "预测桶数量")
	fs.IntVar(&c.period, "period", 24, "季节周期（桶）")
	fs.Float64Var(&c.rpm, "rpm", 2300, "模型 RPM 硬配额")
	fs.Float64Var(&c.tpm, "tpm", 6_500_000, "模型 TPM 硬配额")
	fs.Float64Var(&c.concur, "concur", 32, "模型最大并发配额")
	return c
}

func bucketDuration() time.Duration { return time.Hour }

func (c *commonFlags) quota() domain.Quota {
	return domain.Quota{
		Model:            "gpt-capacity-demo",
		RPM:              c.rpm,
		TPM:              c.tpm,
		MaxConcurrency:   c.concur,
		TokensPerRequest: 1,
	}
}

func writeJSONFile(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func readJSONFile(path string, value any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, value)
}

func loadSamples(dir string) ([]domain.Sample, error) {
	var samples []domain.Sample
	if err := readJSONFile(filepath.Join(dir, samplesFile), &samples); err != nil {
		return nil, err
	}
	return samples, nil
}
