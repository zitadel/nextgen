//go:build !spanner_integration && !spanner_migrate

package spanner

import (
	"context"
	"errors"
)

// Migrate implements [database.Pool] but is unavailable without the
// spanner_integration or spanner_migrate build tag.
func (c *Client) Migrate(_ context.Context) error {
	return errors.New("spanner migrations require build tag spanner_integration or spanner_migrate")
}
