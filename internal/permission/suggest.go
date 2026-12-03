package permission

import (
	"net/url"
	"path/filepath"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

// SuggestResult is a pattern proposed for "always allow" actions.
type SuggestResult struct {
	// Pattern is the rule subject to remember (e.g. "sleep *", "**/*.go").
	// Empty means Always session/save should be hidden.
	Pattern string
	// PersistOK is false for dangerous or overly broad prefixes
	// (Always global hidden; session grant may still use Pattern).
	PersistOK bool
}

// dangerousBashBins are first tokens that must not be auto-persisted.
var dangerousBashBins = map[string]struct{}{
	"rm": {}, "sudo": {}, "curl": {}, "wget": {}, "dd": {},
	"chmod": {}, "chown": {}, "mv": {}, "kill": {}, "pkill": {},
	"shutdown": {}, "reboot": {}, "mkfs": {}, "wipefs": {},
	"python": {}, "python3": {}, "perl": {}, "ruby": {}, "node": {},
	"bash": {}, "sh": {}, "zsh": {}, "eval": {},
}

// multiArgCLIs use "bin subcommand" as the allow prefix when present.
var multiArgCLIs = map[string]struct{}{
	"git": {}, "go": {}, "npm": {}, "npx": {}, "pnpm": {}, "yarn": {},
	"cargo": {}, "make": {}, "docker": {}, "kubectl": {}, "gh": {},
}

// SuggestAllowPattern derives a safe "always allow" pattern for a tool call.
func SuggestAllowPattern(tool, subject string) SuggestResult {
	if tool == "bash" {
		return suggestBash(subject)
	}
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return SuggestResult{}
	}
	switch {
	case tool == "webfetch":
		return suggestURL(subject)
	case tool == "websearch":
		return SuggestResult{Pattern: "*", PersistOK: true}
	case IsEditTool(tool) || tool == "read":
		return suggestPath(subject)
	default:
		return SuggestResult{}
	}
}

// NewAllowRule builds a config rule that allows tool when pattern matches.
func NewAllowRule(tool, pattern string) config.PermissionRule {
	rule := config.PermissionRule{Pattern: pattern}
	switch {
	case tool == "bash":
		rule.Bash = "allow"
	case IsEditTool(tool):
		rule.Edit = "allow"
	default:
		rule.Tools = map[string]string{tool: "allow"}
	}
	return rule
}

func suggestBash(command string) SuggestResult {
	if !simpleBashCommand(command) {
		return SuggestResult{}
	}
	tokens := splitShellTokens(command)
	if len(tokens) == 0 || tokens[0] == "" || strings.ContainsAny(tokens[0], " \t") {
		return SuggestResult{}
	}
	bin := strings.ToLower(filepath.Base(tokens[0]))
	prefix := tokens[0]
	if _, ok := multiArgCLIs[bin]; ok && len(tokens) >= 2 {
		sub := tokens[1]
		if sub == "" {
			return SuggestResult{}
		}
		if !strings.HasPrefix(sub, "-") {
			if strings.ContainsAny(sub, " \t") {
				return SuggestResult{}
			}
			prefix += " " + sub
		}
	}
	if strings.ContainsAny(prefix, "*?[]") {
		return SuggestResult{}
	}
	pattern := prefix + " *"
	_, dangerous := dangerousBashBins[bin]
	return SuggestResult{Pattern: pattern, PersistOK: !dangerous}
}

func suggestURL(raw string) SuggestResult {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return SuggestResult{}
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return SuggestResult{}
	}
	// Match the host and all subpaths (glob-style via matchPattern).
	return SuggestResult{Pattern: "*://" + host + "/*", PersistOK: true}
}

func suggestPath(path string) SuggestResult {
	// Multi-path subjects ("a, b") — use first path only.
	if i := strings.Index(path, ", "); i >= 0 {
		path = strings.TrimSpace(path[:i])
	}
	path = strings.TrimSpace(path)
	if path == "" || strings.Contains(path, "\n") {
		return SuggestResult{}
	}
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	if ext == "" || ext == "." {
		return SuggestResult{Pattern: path, PersistOK: true}
	}
	return SuggestResult{Pattern: "**/*" + ext, PersistOK: true}
}

func splitShellTokens(s string) []string {
	var tokens []string
	var b strings.Builder
	inQuote := rune(0)
	started := false
	flush := func() {
		if !started {
			return
		}
		tokens = append(tokens, b.String())
		b.Reset()
		started = false
	}
	for _, r := range s {
		switch {
		case inQuote != 0:
			if r == inQuote {
				inQuote = 0
			} else {
				b.WriteRune(r)
			}
		case r == '\'' || r == '"':
			inQuote = r
			started = true
		case r == ' ' || r == '\t':
			flush()
		default:
			b.WriteRune(r)
			started = true
		}
	}
	flush()
	return tokens
}
