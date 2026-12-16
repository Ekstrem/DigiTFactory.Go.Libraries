package postgres

import (
	"fmt"
	"regexp"
	"strings"
)

var safeReadPostgreSQLIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// quoteQualifiedTableName accepts an unquoted table or schema.table name.
// Dynamic names use a deliberately narrow ASCII grammar and are quoted after
// validation. SQL fragments, pre-quoted names, whitespace and dots inside a
// single identifier are rejected rather than interpolated.
func quoteQualifiedTableName(tableName string) (string, error) {
	parts := strings.Split(tableName, ".")
	if len(parts) < 1 || len(parts) > 2 {
		return "", fmt.Errorf("unsafe PostgreSQL table name %q", tableName)
	}
	quoted := make([]string, len(parts))
	for i, part := range parts {
		var err error
		quoted[i], err = quoteReadPostgreSQLIdentifier(part)
		if err != nil {
			return "", fmt.Errorf("unsafe PostgreSQL table name %q: %w", tableName, err)
		}
	}
	return strings.Join(quoted, "."), nil
}

func quoteReadPostgreSQLIdentifier(identifier string) (string, error) {
	// PostgreSQL's 63-byte identifier limit is unambiguous for this ASCII
	// grammar. Reject SQL punctuation instead of attempting to sanitize it.
	if len(identifier) == 0 || len(identifier) > 63 || !safeReadPostgreSQLIdentifier.MatchString(identifier) {
		return "", fmt.Errorf("unsafe PostgreSQL identifier %q", identifier)
	}
	return `"` + identifier + `"`, nil
}
