// Package hierarchy 维护平台、租户、功能、运行中任务四级节点的父子关系，
// 并提供从任意节点向平台回溯的祖先链。
package hierarchy

import (
	"errors"
	"fmt"

	"policyreview/internal/domain"
)

// Tree 保存全部作用域节点及其父节点索引。
type Tree struct {
	nodes  map[string]domain.Scope
	parent map[string]string
}

// New 根据规则与任务中出现的全部作用域构建层级树。
func New(rules []domain.Rule, tasks []domain.Task) (*Tree, error) {
	t := &Tree{
		nodes:  make(map[string]domain.Scope),
		parent: make(map[string]string),
	}

	for _, rule := range rules {
		if err := t.add(rule.Scope); err != nil {
			return nil, err
		}
	}

	// 运行中任务本身构成 task 层节点，其父节点为所属功能。
	for _, task := range tasks {
		taskScope := domain.Scope{
			Kind:     domain.ScopeTask,
			ID:       task.ID,
			ParentID: task.FunctionID,
		}
		if err := t.add(taskScope); err != nil {
			return nil, err
		}
	}

	if err := t.validate(); err != nil {
		return nil, err
	}
	return t, nil
}

func key(kind domain.ScopeKind, id string) string {
	return string(kind) + ":" + id
}

func (t *Tree) add(scope domain.Scope) error {
	if scope.Kind.Level() < 0 {
		return fmt.Errorf("未知的作用域类型 %q", scope.Kind)
	}
	k := key(scope.Kind, scope.ID)
	if existing, ok := t.nodes[k]; ok && existing.ParentID != scope.ParentID {
		return fmt.Errorf("节点 %s 出现冲突的父节点: %q 与 %q", k, existing.ParentID, scope.ParentID)
	}
	t.nodes[k] = scope
	if scope.ParentID != "" {
		t.parent[k] = scope.ParentID
	}
	return nil
}

func (t *Tree) validate() error {
	for k, scope := range t.nodes {
		if scope.Kind == domain.ScopePlatform {
			if scope.ParentID != "" {
				return fmt.Errorf("平台节点 %s 不应设置父节点", k)
			}
			continue
		}
		parentKey := t.parentKeyFor(scope)
		if _, ok := t.nodes[parentKey]; !ok {
			return fmt.Errorf("节点 %s 的父节点 %q 不存在", k, parentKey)
		}
	}
	return nil
}

func (t *Tree) parentKeyFor(scope domain.Scope) string {
	parentKind := parentKind(scope.Kind)
	return key(parentKind, scope.ParentID)
}

func parentKind(kind domain.ScopeKind) domain.ScopeKind {
	switch kind {
	case domain.ScopeTenant:
		return domain.ScopePlatform
	case domain.ScopeFunction:
		return domain.ScopeTenant
	case domain.ScopeTask:
		return domain.ScopeFunction
	default:
		return ""
	}
}

// ErrCycle 表示层级中存在环。
var ErrCycle = errors.New("作用域层级中存在环")

// Chain 返回从给定节点向平台方向的有序作用域链，
// 结果顺序为：节点自身 -> 父节点 -> ... -> 平台节点。
func (t *Tree) Chain(kind domain.ScopeKind, id string) ([]domain.Scope, error) {
	k := key(kind, id)
	scope, ok := t.nodes[k]
	if !ok {
		return nil, fmt.Errorf("作用域节点 %s 不存在", k)
	}

	seen := make(map[string]bool)
	chain := make([]domain.Scope, 0, 4)
	current := scope
	for {
		ck := key(current.Kind, current.ID)
		if seen[ck] {
			return nil, fmt.Errorf("%w: %s", ErrCycle, ck)
		}
		seen[ck] = true
		chain = append(chain, current)
		if current.Kind == domain.ScopePlatform {
			break
		}
		parent, ok := t.nodes[t.parentKeyFor(current)]
		if !ok {
			return nil, fmt.Errorf("节点 %s 的父节点缺失", ck)
		}
		current = parent
	}
	return chain, nil
}

// Scopes 返回树中全部节点。
func (t *Tree) Scopes() []domain.Scope {
	out := make([]domain.Scope, 0, len(t.nodes))
	for _, scope := range t.nodes {
		out = append(out, scope)
	}
	return out
}
