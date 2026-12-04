package queue

import (
	"context"
	"time"

	"multimodal-upload/internal/mockscan"
	"multimodal-upload/internal/model"
)

func (m *Manager) worker(ctx context.Context, kind model.MediaKind, workerID int) {
	for {
		select {
		case <-ctx.Done():
			return
		case att := <-m.queues[kind]:
			m.process(ctx, att, workerID)
		}
	}
}

// process runs scan then multimodal parse for one attachment. The
// original file is always retained on disk regardless of outcome.
func (m *Manager) process(parent context.Context, queued *model.Attachment, workerID int) {
	att, err := m.state.Update(queued.ID, func(a *model.Attachment) {
		a.Status = model.StatusScanning
		a.ErrorCode = ""
		a.ErrorMsg = ""
		a.ErrorAt = nil
	})
	if err != nil {
		m.log.Error("状态更新失败", "id", queued.ID, "err", err)
		return
	}

	data, err := m.files.ReadAll(att.StoredPath)
	if err != nil {
		m.fail(att.ID, "STORAGE_READ_FAILED", "读取原文件失败: "+err.Error(), nil, true)
		return
	}

	kindCfg := m.cfg.Kinds[att.Kind]
	scanCtx, cancel := context.WithTimeout(parent, kindCfg.ScanTimeout)
	scan := mockscan.Scan(scanCtx, att.Format, att.Kind, data)
	cancel()

	if !scan.OK {
		status := model.StatusFailedRetryable
		if scan.Permanent {
			status = model.StatusFailedPermanent
		}
		m.failWith(att.ID, scan.ErrorCode, scan.Message, scan.ErrorAt, !scan.Permanent, status)
		return
	}

	_, _ = m.state.Update(att.ID, func(a *model.Attachment) {
		a.Status = model.StatusReady
		if scan.Recognized.Dimensions != "" {
			a.Result = map[string]string{"dimensions": scan.Recognized.Dimensions}
		}
	})

	fresh, ok := m.state.Get(att.ID)
	if !ok {
		m.fail(att.ID, "STATE_LOST", "状态记录丢失", nil, false)
		return
	}
	parse := mockscan.Parse(fresh, data)
	_, _ = m.state.Update(att.ID, func(a *model.Attachment) {
		a.Attempts = fresh.Attempts
		if parse.OK {
			a.Status = model.StatusParseSucceeded
			a.Retryable = false
			a.ErrorCode = ""
			a.ErrorMsg = ""
			a.ErrorAt = nil
			if parse.Result != nil {
				if a.Result == nil {
					a.Result = map[string]string{}
				}
				for key, value := range parse.Result {
					a.Result[key] = value
				}
			}
			return
		}
		a.Status = model.StatusParseFailed
		a.Retryable = true
		a.ErrorCode = parse.ErrorCode
		a.ErrorMsg = parse.Message
		a.ErrorAt = parse.ErrorAt
	})
}

func (m *Manager) fail(id, code, message string, loc *model.ErrorLocation, retryable bool) {
	m.failWith(id, code, message, loc, retryable, model.StatusFailedRetryable)
}

func (m *Manager) failWith(id, code, message string, loc *model.ErrorLocation, retryable bool, status model.AttachmentStatus) {
	_, err := m.state.Update(id, func(a *model.Attachment) {
		a.Status = status
		a.Retryable = retryable
		a.ErrorCode = code
		a.ErrorMsg = message
		a.ErrorAt = loc
		a.UpdatedAt = time.Now().UTC()
	})
	if err != nil {
		m.log.Error("失败状态落盘失败", "id", id, "err", err)
	}
}
