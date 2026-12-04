package merge

import (
	"strings"
	"unicode"
)

// SimilarityThreshold is the bigram-Jaccard score at or above which two
// differently edited paragraphs are considered semantically close rather
// than independent rewrites. Conflicting edits below this score are still
// surfaced as conflicts, but flagged as stronger semantic divergence.
const SimilarityThreshold = 0.34

// tokenize splits text into lowercase word tokens. Runs of Latin letters or
// digits become one token each; individual CJK ideographs become tokens so
// that Chinese text can be compared without a third-party segmenter.
func tokenize(text string) []string {
	text = strings.ToLower(text)
	var tokens []string
	var latin strings.Builder

	flushLatin := func() {
		if latin.Len() > 0 {
			tokens = append(tokens, latin.String())
			latin.Reset()
		}
	}

	for _, r := range text {
		switch {
		case unicode.Is(unicode.Latin, r) || unicode.IsDigit(r):
			latin.WriteRune(r)
		case unicode.Is(unicode.Han, r):
			flushLatin()
			tokens = append(tokens, string(r))
		default:
			flushLatin()
		}
	}
	flushLatin()
	return tokens
}

// bigrams returns the multiset of adjacent token pairs plus single tokens,
// keyed for set comparison. Han text therefore gets character bigrams while
// Latin text gets word-level bigrams.
func bigrams(tokens []string) map[string]struct{} {
	set := make(map[string]struct{}, len(tokens)*2)
	for i, tok := range tokens {
		set[tok] = struct{}{}
		if i+1 < len(tokens) {
			set[tok+"|"+tokens[i+1]] = struct{}{}
		}
	}
	return set
}

// Similarity returns a Jaccard score in [0,1] between two texts based on
// their token bigram sets. Two empty texts are treated as identical.
func Similarity(a, b string) float64 {
	left := bigrams(tokenize(a))
	right := bigrams(tokenize(b))
	if len(left) == 0 && len(right) == 0 {
		return 1
	}
	if len(left) == 0 || len(right) == 0 {
		return 0
	}

	intersection := 0
	for gram := range left {
		if _, ok := right[gram]; ok {
			intersection++
		}
	}
	union := len(left) + len(right) - intersection
	return float64(intersection) / float64(union)
}
