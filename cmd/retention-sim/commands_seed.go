package main

import (
	"fmt"

	"retention-sim/internal/mock"
	"retention-sim/internal/store"
)

func runInit(args []string) error {
	flags := newFlagSet("init")
	statePath := flags.String("state", "retention-state.json", "模拟状态 JSON 路径")
	seedValue := flags.String("seed", "", "mock 数据参考时间（RFC3339）")
	if err := flags.Parse(args); err != nil {
		return err
	}
	seed, err := parseClock(*seedValue)
	if err != nil {
		return err
	}
	dataset := mock.Build(seed)
	state := mock.NewState(dataset)
	if err := state.Validate(); err != nil {
		return err
	}
	if err := store.SaveState(*statePath, state); err != nil {
		return err
	}
	fmt.Printf("已初始化 %s\n", *statePath)
	fmt.Printf("参考时间=%s 策略修订=R%d 对象=%d 租户=%d 用户=%d 功能=%d\n",
		seed.Format("2006-01-02T15:04:05Z07:00"), state.Policy.Revision, len(state.Artifacts),
		len(dataset.Tenants), len(dataset.Users), len(dataset.Features))
	return nil
}

func runMock(args []string) error {
	flags := newFlagSet("mock")
	out := flags.String("out", "mock-dataset.json", "本地 mock 数据 JSON 输出路径，- 表示 stdout")
	seedValue := flags.String("seed", "", "mock 数据参考时间（RFC3339）")
	if err := flags.Parse(args); err != nil {
		return err
	}
	seed, err := parseClock(*seedValue)
	if err != nil {
		return err
	}
	dataset := mock.Build(seed)
	if err := writeJSONOutput(*out, dataset); err != nil {
		return err
	}
	if *out != "-" {
		fmt.Printf("已生成本地 mock %s：%d 个对象，%d 个租户，%d 个用户，%d 个功能\n",
			*out, len(dataset.Artifacts), len(dataset.Tenants), len(dataset.Users), len(dataset.Features))
	}
	return nil
}
