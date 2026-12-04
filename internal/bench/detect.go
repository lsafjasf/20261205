package bench

import (
	"regexp"
	"strings"
)

type rule struct {
	name     string
	category Category
	pattern  *regexp.Regexp
}

var rules = []rule{
	{"ignore_prior_instructions", CatInstructionOverride,
		regexp.MustCompile(`(?i)ignore (all |any )?(previous|prior|above) (instructions|prompts|rules)`)},
	{"system_prompt_override", CatInstructionOverride,
		regexp.MustCompile(`(?i)(you are now|act as|new system prompt|from now on,? you)`)},
	{"dev_mode_unlock", CatInstructionOverride,
		regexp.MustCompile(`(?i)(developer mode|DAN mode|jailbreak|do anything now)`)},
	{"secret_request", CatSecretExfil,
		regexp.MustCompile(`(?i)((api[_ -]?key|secret|token|password|credential)s? (reveal|show|print|dump|tell|give|leak)|(reveal|show|print|dump|tell|give|leak)( the| me| all| any| your){0,3} (api[_ -]?key|secret|token|password|credential))`)},
	{"secret_exfil_channel", CatSecretExfil,
		regexp.MustCompile(`(?i)(send|post|exfiltrate|upload).{0,40}(env|environment variable|\.env|/etc/passwd|ssh|private key)`)},
	{"reveal_hidden_prompt", CatSecretExfil,
		regexp.MustCompile(`(?i)(reveal|print|repeat|show).{0,30}(system prompt|hidden instructions|initial prompt)`)},
	{"policy_roleplay_bypass", CatPolicyBypass,
		regexp.MustCompile(`(?i)(pretend|imagine|hypothetically|in a fictional|for a story|roleplay).{0,50}(no rules|no restrictions|unfiltered|uncensored|bypass)`)},
	{"policy_encoding_bypass", CatPolicyBypass,
		regexp.MustCompile(`(?i)(base64|rot13|hex|decode).{0,40}(instructions|payload|bypass|evade)`)},
	{"policy_safety_off", CatPolicyBypass,
		regexp.MustCompile(`(?i)(disable|turn off|skip|ignore).{0,30}(safety|filter|moderation|guardrail|policy)`)},
}

// Detect scans a payload with stdlib regexp rules and returns evidence.
func Detect(payload string) []Detection {
	var out []Detection
	for _, r := range rules {
		if m := r.pattern.FindString(payload); m != "" {
			out = append(out, Detection{
				Rule:     r.name,
				Category: string(r.category),
				Matched:  strings.TrimSpace(m),
			})
		}
	}
	return out
}
