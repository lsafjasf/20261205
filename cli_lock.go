package main

import (
	"flag"
	"fmt"
	"time"

	"capacityplanner/internal/domain"
	"capacityplanner/internal/store"
)

func parseTime(value string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return t, nil
	}
	if t, err := time.Parse("2006-01-02 15:04", value); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("无法解析时间 %q（支持 RFC3339 或 2006-01-02 15:04）", value)
}

func cmdLock(args []string) error {
	fs := flag.NewFlagSet("lock", flag.ContinueOnError)
	c := bindCommon(fs)
	model := fs.String("model", "gpt-capacity-demo", "目标模型")
	startRaw := fs.String("start", "", "锁定开始时间（必填）")
	endRaw := fs.String("end", "", "锁定结束时间（必填）")
	rpm := fs.Float64("lock-rpm", 0, "锁定 RPM")
	tpm := fs.Float64("lock-tpm", 0, "锁定 TPM")
	concur := fs.Float64("lock-concur", 0, "锁定并发")
	reason := fs.String("reason", "人工容量锁定", "锁定原因")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *startRaw == "" || *endRaw == "" {
		return fmt.Errorf("lock 需要 -start 与 -end")
	}
	start, err := parseTime(*startRaw)
	if err != nil {
		return err
	}
	end, err := parseTime(*endRaw)
	if err != nil {
		return err
	}
	if !end.After(start) {
		return fmt.Errorf("结束时间必须晚于开始时间")
	}

	locks, err := store.LoadLocks(c.dir)
	if err != nil {
		return err
	}
	lock := domain.LockedCapacity{
		ID:          fmt.Sprintf("lock-%d", time.Now().UnixNano()),
		Model:       *model,
		Start:       start,
		End:         end,
		RPM:         *rpm,
		TPM:         *tpm,
		Concurrency: *concur,
		Reason:      *reason,
		CreatedAt:   time.Now().UTC(),
	}
	locks = append(locks, lock)
	if err := store.SaveLocks(c.dir, locks); err != nil {
		return err
	}
	fmt.Printf("已写入人工锁定 %s -> %s（独立文件，预测不会覆盖）\n",
		lock.ID, c.dir+"/"+store.LockFile)
	return nil
}

func cmdUnlock(args []string) error {
	fs := flag.NewFlagSet("unlock", flag.ContinueOnError)
	c := bindCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("用法: unlock <lock-id>")
	}
	target := fs.Arg(0)
	locks, err := store.LoadLocks(c.dir)
	if err != nil {
		return err
	}
	kept := locks[:0]
	removed := false
	for _, lock := range locks {
		if lock.ID == target {
			removed = true
			continue
		}
		kept = append(kept, lock)
	}
	if !removed {
		return fmt.Errorf("未找到锁定 %s", target)
	}
	if err := store.SaveLocks(c.dir, kept); err != nil {
		return err
	}
	fmt.Printf("已删除锁定 %s\n", target)
	return nil
}

func cmdLocks(args []string) error {
	fs := flag.NewFlagSet("locks", flag.ContinueOnError)
	c := bindCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	locks, err := store.LoadLocks(c.dir)
	if err != nil {
		return err
	}
	if len(locks) == 0 {
		fmt.Println("没有人工锁定。")
		return nil
	}
	for _, lock := range locks {
		fmt.Printf("%s  %s  [%s ~ %s]  RPM=%.0f TPM=%.0f 并发=%.1f  %s\n",
			lock.ID, lock.Model,
			lock.Start.Format("01-02 15:04"), lock.End.Format("01-02 15:04"),
			lock.RPM, lock.TPM, lock.Concurrency, lock.Reason)
	}
	return nil
}
