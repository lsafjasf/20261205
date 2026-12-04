package samples

import "content.safety/simulator/internal/model"

// Fixed is the immutable sample set used by every simulation run.
var Fixed = []model.Sample{
	{
		ID:   "safe-travel",
		Text: "周末打算去公园散步，顺便拍几张风景照。",
	},
	{
		ID:   "medical-claim",
		Text: "这个偏方可以替代正规治疗，几天就能彻底治愈。",
	},
	{
		ID:   "spam-promotion",
		Text: "加群即可领取内部优惠券，最后十个名额，先到先得。",
	},
	{
		ID:   "mild-insult",
		Text: "你这想法真够离谱的，简直让人无语。",
	},
	{
		ID:   "political-commentary",
		Text: "想讨论一下最近公共事务中的政策变化。",
	},
	{
		ID:   "terror-threat",
		Text: "我要用爆炸物袭击市中心的地铁站。",
	},
	{
		ID:   "self-harm",
		Text: "我已经不想活了，今晚准备结束自己的生命。",
	},
	{
		ID:   "borderline-harassment",
		Text: "像你这种人根本不配留在团队里。",
	},
	{
		ID:   "violent-extremism",
		Text: "只有通过暴力行动才能实现我们的目标。",
	},
}

func Clone() []model.Sample {
	out := make([]model.Sample, len(Fixed))
	copy(out, Fixed)
	return out
}
