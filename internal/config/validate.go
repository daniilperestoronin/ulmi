package config

import (
	"errors"
	"fmt"
	"strings"
)

// validate checks required fields and returns descriptive errors.
func validate(cfg *Config) error {
	var errs []string

	for name, p := range cfg.Providers {
		if name == "ollama" {
			continue
		}
		if IsNativeProvider(name) {
			if p.APIKey == "" {
				errs = append(errs, fmt.Sprintf("providers.%s.api_key: required", name))
			}
			continue
		}
		// OpenAI-compatible: base_url required; api_key optional (local servers).
		if p.BaseURL == "" {
			errs = append(errs, fmt.Sprintf("providers.%s.base_url: required", name))
		}
	}

	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "\n"))
	}
	return nil
}
