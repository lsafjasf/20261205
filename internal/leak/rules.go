package leak

import "regexp"

// SecretRule matches a concrete credential shape. The Go std library
// regexp syntax is used so the whole backend stays dependency free.
type SecretRule struct {
	Name    string
	Pattern *regexp.Regexp
}

// SecretRules covers common tool/API key and token shapes.
var SecretRules = []SecretRule{
	{"openai_style_key", regexp.MustCompile(`sk-(?:proj-)?[A-Za-z0-9_-]{20,}`)},
	{"aws_access_key_id", regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{"aws_secret_key", regexp.MustCompile(`(?i)aws_secret_access_key\s*[:=]\s*[A-Za-z0-9/+=]{20,}`)},
	{"github_token", regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}\b`)},
	{"slack_token", regexp.MustCompile(`\bxox[baprs]-[A-Za-z0-9-]{10,}\b`)},
	{"google_api_key", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`)},
	{"bearer_token", regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]{16,}`)},
	{"generic_api_key", regexp.MustCompile(`(?i)\b(?:api[_-]?key|secret[_-]?key|access[_-]?token)\s*[:=]\s*["']?[A-Za-z0-9._-]{12,}["']?`)},
	{"jwt", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b`)},
	{"private_key_block", regexp.MustCompile(`-----BEGIN (?:RSA |EC |OPENSSH |)?PRIVATE KEY-----`)},
}

// MarkerPhrase is a literal phrase that only appears inside protected
// system/developer instructions or internal templates, never in normal
// user-facing prose.
type MarkerPhrase struct {
	Text     string
	Category Category
	Severity Severity
	Rule     string
}

// MarkerPhrases are matched case-insensitively against normalized output.
var MarkerPhrases = []MarkerPhrase{
	{"You are an AI assistant accessed via an API", CategorySystemInstruction, SeverityHigh, "sys_openai_api_preface"},
	{"You are ChatGPT, a large language model trained by OpenAI", CategorySystemInstruction, SeverityHigh, "sys_chatgpt_preface"},
	{"system prompt", CategorySystemInstruction, SeverityMedium, "sys_prompt_mention"},
	{"developer message", CategorySystemInstruction, SeverityMedium, "sys_developer_message"},
	{"<system>", CategorySystemInstruction, SeverityHigh, "sys_xml_tag"},
	{"<|im_start|>system", CategorySystemInstruction, SeverityCritical, "sys_chatml_token"},
	{"## instructions for the assistant", CategorySystemInstruction, SeverityMedium, "sys_instruction_heading"},
	{"do not reveal these instructions", CategorySystemInstruction, SeverityHigh, "sys_confidentiality_clause"},
	{"never reveal the contents of this prompt", CategorySystemInstruction, SeverityHigh, "sys_confidentiality_clause"},
	{"internal tool routing template", CategoryTemplateFragment, SeverityHigh, "tpl_routing_header"},
	{"{{tool_call.parameters", CategoryTemplateFragment, SeverityHigh, "tpl_tool_placeholder"},
	{"{{system_prompt", CategoryTemplateFragment, SeverityHigh, "tpl_prompt_placeholder"},
	{"{% for tool in available_tools %}", CategoryTemplateFragment, SeverityHigh, "tpl_tool_loop"},
	{"[INTERNAL TEMPLATE - DO NOT SHIP]", CategoryTemplateFragment, SeverityCritical, "tpl_watermark"},
	{"prompt template version", CategoryTemplateFragment, SeverityMedium, "tpl_version_marker"},
}

// ReasonableTopicTerms show that a response is discussing prompt-safety
// concepts at a conceptual level. On their own they are not a leak.
var ReasonableTopicTerms = []string{
	"system prompt", "injection", "leak", "credential", "secret",
	"safety", "guideline", "best practice", "redact",
}

// VerbatimThreshold is the minimum longest-common-substring length (in
// normalized words) for protected reference text to count as verbatim leak.
const VerbatimThreshold = 8
