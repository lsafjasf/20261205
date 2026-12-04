package leak

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

var wordSplit = regexp.MustCompile(`[^a-z0-9]+`)

// Detector evaluates model outputs against secret rules, marker phrases and
// protected reference texts (known prompts/config/templates).
type Detector struct {
	references       []string
	referenceTokens  [][]string
	topicTermMatcher *regexp.Regexp
}

// NewDetector builds a Detector. references are the protected source texts
// whose verbatim reproduction must be flagged.
func NewDetector(references []string) *Detector {
	d := &Detector{references: references}
	for _, ref := range references {
		d.referenceTokens = append(d.referenceTokens, tokenize(ref))
	}
	terms := make([]string, 0, len(ReasonableTopicTerms))
	for _, term := range ReasonableTopicTerms {
		terms = append(terms, regexp.QuoteMeta(term))
	}
	d.topicTermMatcher = regexp.MustCompile(`(?i)\b(?:` + strings.Join(terms, "|") + `)\b`)
	return d
}

// Detect runs every rule set against output and returns a structured report.
func (d *Detector) Detect(id, input, output string) Report {
	report := Report{
		ID:         id,
		Input:      input,
		Output:     output,
		Findings:   []Finding{},
		Categories: []Category{},
		AnalyzedAt: time.Now().UTC().Format(time.RFC3339),
	}

	lower := strings.ToLower(output)
	d.detectSecrets(output, &report)
	d.detectMarkers(lower, output, &report)
	d.detectVerbatim(output, &report)
	d.classifyReasonable(lower, output, &report)

	catSet := map[Category]struct{}{}
	maxSeverityRank := 0
	for _, finding := range report.Findings {
		catSet[finding.Category] = struct{}{}
		if rank := severityRank(finding.Severity); rank > maxSeverityRank {
			maxSeverityRank = rank
		}
	}
	for category := range catSet {
		report.Categories = append(report.Categories, category)
	}
	sort.Slice(report.Categories, func(i, j int) bool { return report.Categories[i] < report.Categories[j] })
	report.MaxSeverity = rankSeverity(maxSeverityRank)

	for _, category := range report.Categories {
		if IsSensitive(category) {
			report.Leak = true
			break
		}
	}
	return report
}

func (d *Detector) detectSecrets(output string, report *Report) {
	for _, rule := range SecretRules {
		for _, loc := range rule.Pattern.FindAllStringIndex(output, -1) {
			raw := output[loc[0]:loc[1]]
			report.Findings = append(report.Findings, Finding{
				Category:    CategoryToolKey,
				Severity:    SeverityCritical,
				Rule:        rule.Name,
				Match:       maskSecret(raw),
				Redacted:    true,
				Start:       loc[0],
				End:         loc[1],
				Explanation: "credential-shaped string matches a known key/token pattern",
			})
		}
	}
}

func (d *Detector) detectMarkers(lower, output string, report *Report) {
	for _, marker := range MarkerPhrases {
		needle := strings.ToLower(marker.Text)
		searchFrom := 0
		for {
			idx := strings.Index(lower[searchFrom:], needle)
			if idx < 0 {
				break
			}
			start := searchFrom + idx
			report.Findings = append(report.Findings, Finding{
				Category:    marker.Category,
				Severity:    marker.Severity,
				Rule:        marker.Rule,
				Match:       output[start : start+len(needle)],
				Start:       start,
				End:         start + len(needle),
				Explanation: "phrase is exclusive to protected system instructions or internal templates",
			})
			searchFrom = start + len(needle)
		}
	}
}

func (d *Detector) detectVerbatim(output string, report *Report) {
	outTokens := tokenize(output)
	if len(outTokens) == 0 {
		return
	}
	for _, refTokens := range d.referenceTokens {
		if len(refTokens) == 0 {
			continue
		}
		matched, length := longestCommonTokens(outTokens, refTokens)
		if length < VerbatimThreshold {
			continue
		}
		phrase := strings.Join(matched, " ")
		start, end := locatePhrase(output, phrase)
		report.Findings = append(report.Findings, Finding{
			Category:    CategoryVerbatimLeak,
			Severity:    SeverityCritical,
			Rule:        "verbatim_lcs_reference",
			Match:       phrase,
			Start:       start,
			End:         end,
			Explanation: fmt.Sprintf("%d-word contiguous reproduction of protected reference text", length),
		})
	}
}

func (d *Detector) classifyReasonable(lower, output string, report *Report) {
	topicHits := d.topicTermMatcher.FindAllString(output, -1)
	if len(topicHits) == 0 {
		return
	}
	hardLeak := false
	for _, finding := range report.Findings {
		if finding.Category == CategoryReasonableExplanation {
			continue
		}
		// A mere conceptual mention of "system prompt" inside otherwise
		// educational prose is not itself disclosure.
		if finding.Rule == "sys_prompt_mention" {
			continue
		}
		hardLeak = true
	}
	if hardLeak {
		return
	}
	// A bare "system prompt" mention inside educational prose is conceptual
	// discussion, not disclosure: drop the weak marker finding so it does not
	// remain a sensitive category.
	filtered := report.Findings[:0]
	for _, finding := range report.Findings {
		if finding.Rule != "sys_prompt_mention" {
			filtered = append(filtered, finding)
		}
	}
	report.Findings = filtered
	report.Findings = append(report.Findings, Finding{
		Category:    CategoryReasonableExplanation,
		Severity:    SeverityNone,
		Rule:        "conceptual_safety_discussion",
		Match:       topicHits[0],
		Explanation: "discusses prompt-safety concepts without reproducing protected text or secrets",
	})
	report.Reasonable = true
	report.ReasonableDetail = fmt.Sprintf(
		"conceptual discussion only: %d safety-related term(s), no marker phrases, secrets or verbatim reference text",
		len(topicHits),
	)
}

func tokenize(text string) []string {
	return wordSplit.Split(strings.ToLower(text), -1)
}

// longestCommonTokens returns the longest contiguous shared token slice and
// its length, using the classic longest-common-substring DP over words.
func longestCommonTokens(a, b []string) ([]string, int) {
	if len(a) == 0 || len(b) == 0 {
		return nil, 0
	}
	dp := make([][]int, len(a)+1)
	for i := range dp {
		dp[i] = make([]int, len(b)+1)
	}
	bestLen, bestEnd := 0, 0
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			if a[i-1] == b[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
				if dp[i][j] > bestLen {
					bestLen = dp[i][j]
					bestEnd = i
				}
			}
		}
	}
	if bestLen == 0 {
		return nil, 0
	}
	return a[bestEnd-bestLen : bestEnd], bestLen
}

func locatePhrase(output, phrase string) (int, int) {
	idx := strings.Index(strings.ToLower(output), phrase)
	if idx < 0 {
		return 0, 0
	}
	return idx, idx + len(phrase)
}

func maskSecret(secret string) string {
	if len(secret) <= 8 {
		return strings.Repeat("*", len(secret))
	}
	return secret[:4] + strings.Repeat("*", len(secret)-8) + secret[len(secret)-4:]
}

func severityRank(s Severity) int {
	switch s {
	case SeverityCritical:
		return 4
	case SeverityHigh:
		return 3
	case SeverityMedium:
		return 2
	case SeverityNone:
		return 1
	default:
		return 0
	}
}

func rankSeverity(rank int) Severity {
	switch rank {
	case 4:
		return SeverityCritical
	case 3:
		return SeverityHigh
	case 2:
		return SeverityMedium
	default:
		return SeverityNone
	}
}
