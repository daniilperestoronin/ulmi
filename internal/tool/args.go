package tool

import "encoding/json"

// NormalizeArgs copies values from alias keys into canonical keys when the
// canonical key is missing or empty. Local models (e.g. qwen3-coder) often
// emit filename/filecontent instead of path/content.
//
// aliases maps canonical key -> alternate keys to accept.
func NormalizeArgs(raw json.RawMessage, aliases map[string][]string) json.RawMessage {
	if len(raw) == 0 || len(aliases) == 0 {
		return raw
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return raw
	}
	changed := false
	for canonical, alts := range aliases {
		if nonEmptyString(m[canonical]) {
			continue
		}
		for _, alt := range alts {
			if nonEmptyString(m[alt]) {
				m[canonical] = m[alt]
				changed = true
				break
			}
		}
	}
	if !changed {
		return raw
	}
	out, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return out
}

func nonEmptyString(v any) bool {
	s, ok := v.(string)
	return ok && s != ""
}
