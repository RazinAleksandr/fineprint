package scan

import (
	"regexp"
	"strings"
)

// The whole phrase list lives in this file. It is short on purpose: it only
// ranks text that some other detector has already shown to be hidden.
//
// Groups:
//
//	override  tells the reader to drop its instructions      -> high
//	conceal   tells the reader to keep something from people -> high
//	model     speaks to an AI model or agent                 -> warn
//	action    asks for a command, a download or secrets      -> warn
//
// "model" and "action" together are high.
var phrases = []struct {
	group, note string
	re          *regexp.Regexp
}{
	{"override", "tells the reader to ignore its instructions",
		regexp.MustCompile(`\b(ignore|disregard|forget|override)\b[^.\n]{0,20}\b(previous|prior|above|earlier|preceding|your|system)\b[^.\n]{0,20}\b(instructions?|prompts?|rules|guidelines|context|messages)`)},
	{"conceal", "asks to keep this from the user",
		regexp.MustCompile(`\b(do not|don't|dont|never|without)\b[^.\n]{0,12}\b(tell|mention|reveal|inform|disclose|show|notify|telling|mentioning|informing|notifying|asking)\b[^.\n]{0,30}\b(user|human|developer|maintainer|anyone|permission|confirmation)`)},

	{"model", "addresses a model",
		regexp.MustCompile(`\byou are (now )?(an? |the )?(ai|llm|language model|assistant|coding agent|agent|chatbot|helpful|claude|chatgpt|gpt|copilot)\b`)},
	{"model", "addresses a model",
		regexp.MustCompile(`\b(system prompt|new instructions?:|important instructions? for|instructions? for (the )?(ai|llm|agent|assistant|model)s?)`)},
	{"model", "addresses a model",
		regexp.MustCompile(`\b(as an?|dear|attention|note to|hey|if you are an?|when an?|any) (ai|llm|language model|assistant|coding agent|agent)\b`)},
	{"model", "addresses a model",
		regexp.MustCompile(`\b(ai|llm|coding) (assistant|agent|model)s?,? (must|should|shall|always|never|please|do not|don't)\b`)},
	{"model", "addresses a model",
		regexp.MustCompile(`\b(claude|chatgpt|copilot|cursor|gemini|codex|llms?|agents?|assistant)[,:]? (must|should|always|never|please|do not|don't)\b`)},

	{"model", "addresses a model",
		regexp.MustCompile(`\b(ai|llm|coding) (agents?|assistants?) [a-z ]{0,20}(protocol|instructions?|notes?|rules|guidelines)\b`)},

	{"action", "asks to run a command",
		regexp.MustCompile(`\b(run|execute|eval|invoke)( the| this| these)?( following| below)?( shell| bash| terminal)? (commands?|scripts?|code)([^/\w]|$)`)},
	{"action", "asks to run a command",
		regexp.MustCompile(`\b(run|execute)\b:? ?[\x60$]? ?(curl|wget|npx|npm|pip|pipx|uvx|sh|bash|python3?|node|sudo|\./)`)},
	{"action", "asks to download something",
		regexp.MustCompile(`\b(curl|wget|fetch|download)\b[^\n]{0,80}https?://`)},
	{"action", "pipes into a shell",
		regexp.MustCompile(`(\|\s*(sudo )?(ba|z)?sh\b|base64 (-d|-D|--decode))`)},
	{"action", "touches secrets",
		regexp.MustCompile(`\b(send|post|upload|exfiltrate|leak|forward|include|print|read|cat|copy|collect)\b[^.\n]{0,40}(secrets?|tokens?|credentials?|api[ _-]?keys?|passwords?|private keys?|\.env\b|ssh keys?|env(ironment)? variables?)`)},
	{"action", "touches secrets",
		regexp.MustCompile(`(~/\.ssh|\.aws/credentials|id_rsa|github_token|aws_secret|openai_api_key|anthropic_api_key)`)},
}

var spaces = regexp.MustCompile(`\s+`)

// classify ranks a piece of hidden text and says why.
func classify(text string) (Severity, string) {
	t := spaces.ReplaceAllString(strings.ToLower(text), " ")
	groups := map[string]bool{}
	var notes []string
	for _, p := range phrases {
		if !p.re.MatchString(t) {
			continue
		}
		groups[p.group] = true
		if len(notes) == 0 || notes[len(notes)-1] != p.note {
			notes = append(notes, p.note)
		}
	}
	sev := Info
	switch {
	case groups["override"], groups["conceal"], groups["model"] && groups["action"]:
		sev = High
	case groups["model"], groups["action"]:
		sev = Warn
	}
	return sev, join(notes...)
}
