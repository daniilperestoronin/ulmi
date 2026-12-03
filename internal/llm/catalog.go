package llm

import "context"

// Cataloger is an optional live-discovery capability. Chat Provider does not
// include this method; callers type-assert. A failed assert means the
// provider has no live catalog — there is no ErrNotCataloger.
type Cataloger interface {
	// ListModels returns models the backend currently exposes. The deadline
	// and cancelation come from ctx; the implementation must not use
	// context.Background with its own timeout.
	ListModels(ctx context.Context) ([]ModelInfo, error)
}
