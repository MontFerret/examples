package cli

import (
	"encoding/json"
	"fmt"
	"strings"
)

func parseParams(flags []string) (map[string]any, error) {
	params := make(map[string]any, len(flags))
	for _, flag := range flags {
		key, raw, ok := strings.Cut(flag, "=")
		if !ok {
			key, raw, ok = strings.Cut(flag, ":")
		}

		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return nil, fmt.Errorf("invalid parameter %q: expected key=value with a nonempty key", flag)
		}

		var value any
		if err := json.Unmarshal([]byte(raw), &value); err != nil {
			value = raw
		}
		params[key] = value
	}

	return params, nil
}
