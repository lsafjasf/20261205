package review

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// Queue 失败任务复核队列。
type Queue struct {
	mu           sync.Mutex
	items        map[string]*ReviewItem // id -> item
	fingerprints map[string]string      // fingerprint -> id
	actions      []ActionRecord
	nextID       int
}

func NewQueue() *Queue {
	return &Queue{
		items:        map[string]*ReviewItem{},
		fingerprints: map[string]string{},
	}
}

// fingerprint 由任务、类型与规范化明细生成，用于通知去重。
func fingerprint(n *Notification) string {
	raw, _ := json.Marshal(n.Detail) // encoding/json 对 map 键排序，输出稳定
	sum := sha256.Sum256([]byte(n.TaskID + "|" + string(n.FailureType) + "|" + string(raw)))
	return hex.EncodeToString(sum[:])
}

// Ingest 校验并汇总通知；重复通知只累计次数，不生成重复复核项。
func (q *Queue) Ingest(n *Notification) (*ReviewItem, bool, error) {
	if err := ValidateNotification(n); err != nil {
		return nil, false, err
	}
	fp := fingerprint(n)

	q.mu.Lock()
	defer q.mu.Unlock()
	if id, ok := q.fingerprints[fp]; ok {
		item := q.items[id]
		item.NotifyCount++
		item.UpdatedAt = time.Now()
		return item, false, nil
	}

	risk, rec := classify(n)
	q.nextID++
	now := time.Now()
	if n.OccurredAt.IsZero() {
		n.OccurredAt = now
	}
	item := &ReviewItem{
		ID:             fmt.Sprintf("RV-%04d", q.nextID),
		Fingerprint:    fp,
		TaskID:         n.TaskID,
		FailureType:    n.FailureType,
		Risk:           risk,
		Recoverability: rec,
		Status:         StatusOpen,
		Detail:         n.Detail,
		NotifyCount:    1,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	q.items[item.ID] = item
	q.fingerprints[fp] = item.ID
	return item, true, nil
}

// Act 复核人处置：重试、降级或关闭，必须记录原因。
func (q *Queue) Act(itemID string, action ActionType, reason, actor string) (*ReviewItem, error) {
	if strings.TrimSpace(reason) == "" {
		return nil, errors.New("处置必须填写原因")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	item, ok := q.items[itemID]
	if !ok {
		return nil, fmt.Errorf("复核项 %s 不存在", itemID)
	}
	switch action {
	case ActionRetry:
		item.Status = StatusRetrying
	case ActionDowngrade:
		item.Risk = RiskLow
		item.Status = StatusDowngraded
	case ActionClose:
		item.Status = StatusClosed
	default:
		return nil, fmt.Errorf("未知处置动作: %q", action)
	}
	item.UpdatedAt = time.Now()
	if strings.TrimSpace(actor) == "" {
		actor = "anonymous"
	}
	q.actions = append(q.actions, ActionRecord{
		ItemID:    itemID,
		Action:    action,
		Reason:    reason,
		Actor:     actor,
		CreatedAt: time.Now(),
	})
	return item, nil
}

// Actions 返回全部处置记录。
func (q *Queue) Actions() []ActionRecord {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]ActionRecord, len(q.actions))
	copy(out, q.actions)
	return out
}

// Result 汇总队列并按风险与可恢复性分组，供复核队列页使用。
func (q *Queue) Result() QueueResult {
	q.mu.Lock()
	defer q.mu.Unlock()
	grouped := map[string]*Group{}
	order := []string{}
	for _, item := range q.items {
		key := string(item.Risk) + "/" + string(item.Recoverability)
		g, ok := grouped[key]
		if !ok {
			g = &Group{Risk: item.Risk, Recoverability: item.Recoverability}
			grouped[key] = g
			order = append(order, key)
		}
		g.Items = append(g.Items, item)
	}
	sort.Slice(order, func(i, j int) bool { return riskRank(grouped[order[i]].Risk) < riskRank(grouped[order[j]].Risk) })
	res := QueueResult{Groups: make([]Group, 0, len(order))}
	for _, key := range order {
		g := grouped[key]
		sort.Slice(g.Items, func(i, j int) bool { return g.Items[i].ID < g.Items[j].ID })
		res.Groups = append(res.Groups, *g)
		res.Total += len(g.Items)
	}
	return res
}

func riskRank(r Risk) int {
	switch r {
	case RiskHigh:
		return 0
	case RiskMedium:
		return 1
	default:
		return 2
	}
}
