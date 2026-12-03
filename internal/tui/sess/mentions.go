package sess

import (
	"context"

	"github.com/daniilperestoronin/ulmi/internal/mention"
)

// ExpandMentions resolves @file mentions in prompt, or returns prompt unchanged.
func ExpandMentions(ctx context.Context, resolver *mention.Resolver, prompt string) string {
	if resolver == nil {
		return prompt
	}
	mentions := mention.Parse(prompt)
	if len(mentions) == 0 {
		return prompt
	}
	resolved, _ := resolver.Resolve(ctx, mentions)
	return mention.BuildUserMessage(prompt, resolved)
}
