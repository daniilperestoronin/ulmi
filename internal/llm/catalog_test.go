package llm_test

import (
	"context"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

type catalogerStub struct{}

func (catalogerStub) ListModels(context.Context) ([]llm.ModelInfo, error) {
	return nil, nil
}

func TestCataloger_TypeAssertOptional(t *testing.T) {
	t.Parallel()
	var c llm.Cataloger = catalogerStub{}
	if _, err := c.ListModels(t.Context()); err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	var p llm.Provider = loggingStub{}
	if _, ok := p.(llm.Cataloger); ok {
		t.Fatal("a chat Provider stub must not satisfy Cataloger")
	}
}
