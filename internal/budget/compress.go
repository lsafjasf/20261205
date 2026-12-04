package budget

import (
	"contextbudget/internal/mock"
	"time"
)

const compressAction = "compress"

// CompressBlock 同步执行本地 mock 压缩并落结果到块上。
// 成功：更新内容与压缩差异，块状态立即重算。
// 失败：写入失败记录与回执，保留原内容，清除处理中标记。
func (e *Engine) CompressBlock(st *State, key string, m *mock.Compressor) (*Compression, *FailureRecord) {
	b := e.Block(st, key)
	at := e.now().UTC().Format(time.RFC3339Nano)
	if b == nil {
		_, f := e.reject(st, key, compressAction, "预算块不存在")
		return nil, f
	}
	if b.Derived {
		_, f := e.reject(st, key, compressAction, "保留空间没有可压缩内容")
		return nil, f
	}

	res := m.Compress(b.Content)
	if res.Failed {
		b.Processing = false
		c := &Compression{
			BeforeTokens: res.BeforeTokens,
			AfterTokens:  res.AfterTokens,
			Status:       StatusOver,
			Error:        res.Error,
			At:           at,
		}
		b.Compress = c
		f := FailureRecord{
			ID:       newID(),
			At:       at,
			BlockKey: key,
			Action:   compressAction,
			Error:    res.Error,
		}
		st.Failures = append(st.Failures, f)
		r := Receipt{ID: newID(), Action: compressAction, At: at, Accepted: false, Detail: res.Error}
		r.Checksum = checksum(r.ID + r.Action + r.At + key + res.Error)
		st.Receipts = append(st.Receipts, r)
		e.prune(st)
		e.Refresh(st)
		b.Processing = false
		return c, &f
	}

	b.Content = res.Compressed
	b.Compress = &Compression{
		BeforeTokens: res.BeforeTokens,
		AfterTokens:  res.AfterTokens,
		SavedTokens:  res.SavedTokens,
		Ratio:        res.Ratio,
		Status:       StatusOK,
		At:           at,
	}
	e.Refresh(st)
	b.Processing = false
	e.accept(st, compressAction, key, "")
	return b.Compress, nil
}

// MarkProcessing 标记块进入处理中，配合异步压缩模拟处理状态刷新。
func (e *Engine) MarkProcessing(st *State, key string, on bool) bool {
	b := e.Block(st, key)
	if b == nil || b.Derived {
		return false
	}
	b.Processing = on
	st.UpdatedAt = e.now().UTC().Format(time.RFC3339Nano)
	return true
}
