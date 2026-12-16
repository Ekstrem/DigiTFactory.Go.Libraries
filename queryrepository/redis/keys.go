package redis

import (
	"strings"

	"github.com/google/uuid"
)

// modelKey is the public, stable versioned key layout:
// {keyPrefix}{modelType}:{id}.
func modelKey(keyPrefix, modelType string, id uuid.UUID) string {
	return keyPrefix + modelType + ":" + id.String()
}

func modelScanPattern(keyPrefix, modelType string) string {
	return escapeRedisMatch(keyPrefix+modelType+":") + "*"
}

func legacyScanPattern(keyPrefix string) string {
	return escapeRedisMatch(keyPrefix) + "*"
}

// escapeRedisMatch makes configured key components literal in a Redis glob.
// UUIDs are canonical and need no escaping.
func escapeRedisMatch(value string) string {
	var escaped strings.Builder
	escaped.Grow(len(value))
	for _, r := range value {
		if strings.ContainsRune(`\*?[]`, r) {
			escaped.WriteByte('\\')
		}
		escaped.WriteRune(r)
	}
	return escaped.String()
}
