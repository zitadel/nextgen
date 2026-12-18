package service_test

import "github.com/zitadel/nextgen/internal/domain"

// hashFixture is a stored hash h as the storage layer reads one back
// ([domain.Hashed.Scan]): the way a test builds a Hashed from a literal,
// since domain has no constructor that wraps an arbitrary string.
func hashFixture(h string) domain.Hashed {
	var out domain.Hashed
	if err := out.Scan(h); err != nil {
		panic(err)
	}
	return out
}
