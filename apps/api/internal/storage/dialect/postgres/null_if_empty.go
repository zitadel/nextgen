package postgres

// nullIfEmpty stores an empty string as NULL, for an optional text column.
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
