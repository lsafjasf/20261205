package mockdata

import "meetingnotes/internal/domain"

// MockTurn is one ASR turn produced by the local mock engine.
type MockTurn struct {
	TurnID       string        `json:"turn_id"`
	Words        []domain.Word `json:"words"`
	Alternatives []string      `json:"alternatives"`
}

// MockDiarization is one local mock speaker decision for a turn.
type MockDiarization struct {
	TurnID     string                    `json:"turn_id"`
	Candidates []domain.SpeakerCandidate `json:"candidates"`
}

// SpeakerRegistry maps stable speaker ids to display names.
var SpeakerRegistry = map[string]string{
	"S1": "张伟",
	"S2": "李娜",
	"S3": "王强",
}

func word(text string, start, end int64, confidence float64) domain.Word {
	return domain.Word{Text: text, StartMS: start, EndMS: end, Confidence: confidence}
}

// TranscriptTurns returns deterministic local mock ASR output.
// The dataset deliberately covers: clean adjacent same-speaker turns,
// a low-confidence word, and a speaker-attribution conflict.
func TranscriptTurns() []MockTurn {
	return []MockTurn{
		{
			TurnID: "T1",
			Words: []domain.Word{
				word("大家", 0, 420, 0.96),
				word("好", 420, 610, 0.95),
				word("，", 610, 700, 0.99),
				word("今天", 700, 1100, 0.94),
				word("我们", 1100, 1450, 0.93),
				word("开", 1450, 1620, 0.92),
				word("项目", 1620, 2000, 0.95),
				word("评审会", 2000, 2600, 0.91),
				word("。", 2600, 2700, 0.98),
			},
			Alternatives: []string{"大家好，今天我们开项目评审会。"},
		},
		{
			TurnID: "T2",
			Words: []domain.Word{
				word("先", 2750, 2950, 0.93),
				word("由", 2950, 3150, 0.9),
				word("我", 3150, 3350, 0.94),
				word("同步", 3350, 3800, 0.92),
				word("整体", 3800, 4200, 0.9),
				word("进度", 4200, 4650, 0.93),
				word("。", 4650, 4750, 0.97),
			},
			Alternatives: []string{"先由我同步整体进度。"},
		},
		{
			TurnID: "T3",
			Words: []domain.Word{
				word("本", 5000, 5250, 0.92),
				word("季度", 5250, 5700, 0.9),
				word("预算", 5700, 6200, 0.68),
				word("执行", 6200, 6650, 0.88),
				word("正常", 6650, 7100, 0.9),
				word("。", 7100, 7200, 0.97),
			},
			Alternatives: []string{"本季度预算执行正常。", "本季度预案执行正常。"},
		},
		{
			TurnID: "T4",
			Words: []domain.Word{
				word("接口", 8000, 8450, 0.91),
				word("联调", 8450, 8950, 0.89),
				word("预计", 8950, 9400, 0.92),
				word("下周", 9400, 9850, 0.9),
				word("完成", 9850, 10300, 0.93),
				word("。", 10300, 10400, 0.98),
			},
			Alternatives: []string{"接口联调预计下周完成。"},
		},
		{
			TurnID: "T5",
			Words: []domain.Word{
				word("我", 12000, 12200, 0.94),
				word("补充", 12200, 12650, 0.91),
				word("一下", 12650, 13050, 0.9),
				word("测试", 13050, 13500, 0.92),
				word("覆盖率", 13500, 14100, 0.89),
				word("已经", 14100, 14550, 0.93),
				word("达标", 14550, 15000, 0.9),
				word("。", 15000, 15100, 0.98),
			},
			Alternatives: []string{"我补充一下测试覆盖率已经达标。"},
		},
		{
			TurnID: "T6",
			Words: []domain.Word{
				word("那", 16000, 16200, 0.92),
				word("今天", 16200, 16600, 0.94),
				word("的", 16600, 16800, 0.95),
				word("会", 16800, 17050, 0.93),
				word("就", 17050, 17250, 0.92),
				word("到", 17250, 17450, 0.94),
				word("这里", 17450, 17900, 0.91),
				word("，", 17900, 18000, 0.98),
				word("散会", 18000, 18500, 0.95),
				word("。", 18500, 18600, 0.99),
			},
			Alternatives: []string{"那今天的会就到这里，散会。"},
		},
	}
}

// Diarization returns deterministic local mock speaker decisions.
func Diarization() []MockDiarization {
	candidate := func(id string, score float64) domain.SpeakerCandidate {
		return domain.SpeakerCandidate{SpeakerID: id, SpeakerName: SpeakerRegistry[id], Score: score}
	}
	return []MockDiarization{
		{TurnID: "T1", Candidates: []domain.SpeakerCandidate{candidate("S1", 0.96), candidate("S2", 0.03), candidate("S3", 0.01)}},
		{TurnID: "T2", Candidates: []domain.SpeakerCandidate{candidate("S1", 0.92), candidate("S2", 0.05), candidate("S3", 0.03)}},
		{TurnID: "T3", Candidates: []domain.SpeakerCandidate{candidate("S2", 0.91), candidate("S1", 0.06), candidate("S3", 0.03)}},
		{TurnID: "T4", Candidates: []domain.SpeakerCandidate{candidate("S3", 0.52), candidate("S2", 0.48), candidate("S1", 0.0)}},
		{TurnID: "T5", Candidates: []domain.SpeakerCandidate{candidate("S2", 0.9), candidate("S3", 0.04), candidate("S1", 0.06)}},
		{TurnID: "T6", Candidates: []domain.SpeakerCandidate{candidate("S1", 0.95), candidate("S2", 0.03), candidate("S3", 0.02)}},
	}
}
