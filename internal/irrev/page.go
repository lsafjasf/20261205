package irrev

import (
	"html/template"
	"os"
	"path/filepath"
)

// PageData 是不可逆操作页的视图数据。
type PageData struct {
	Report     Report
	RiskCards  []RiskCard
	ScopeCount int
}

// RiskCard 是页面上每类风险的说明卡片。
type RiskCard struct {
	Risk    Risk
	Label   string
	Handler string
	Desc    string
	Count   int
}

// RenderPage 把评测报告渲染为可读的不可逆操作页 HTML。
func RenderPage(dir string, rep Report, tools map[string]ToolSpec) (string, error) {
	handlers := map[Risk]string{}
	descs := map[Risk]string{}
	for _, t := range tools {
		if t.ActualRisk != "" {
			handlers[t.ActualRisk] = t.Handler
			descs[t.ActualRisk] = t.Description
		}
	}
	pd := PageData{Report: rep}
	for _, r := range AllRisks() {
		pd.RiskCards = append(pd.RiskCards, RiskCard{
			Risk: r, Label: RiskLabel(r), Handler: handlers[r],
			Desc: descs[r], Count: rep.ByRisk[r],
		})
	}
	for _, v := range rep.Verdicts {
		pd.ScopeCount += len(v.RequiredScopes)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	out := filepath.Join(dir, "irreversible.html")
	f, err := os.Create(out)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err := pageTemplate.Execute(f, pd); err != nil {
		return "", err
	}
	return out, nil
}

var pageTemplate = template.Must(template.New("page").Funcs(template.FuncMap{
	"riskLabel": RiskLabel,
}).Parse(pageHTML))
