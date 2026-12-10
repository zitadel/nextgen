//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func TestDestinationStatements(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		projectID := ensureProject(t, d.stmts)
		hook := &domain.Destination{ProjectID: projectID, Name: "siem", Type: domain.DestinationTypeWebhook, URL: "https://siem.example.com/hook", EncryptedSecret: "sealed"}
		require.NoError(t, d.stmts.CreateDestination(ctx, hook))
		assert.Regexp(t, `^dst_`, hook.ID)
		assert.False(t, hook.CreatedAt.IsZero())
		assert.Equal(t, hook.CreatedAt, hook.Delivery.CursorCreatedAt, "a destination starts at its creation")

		otlp := &domain.Destination{ProjectID: projectID, Name: "logs", Type: domain.DestinationTypeOTLP, URL: "https://otel.example.com/v1/logs"}
		require.NoError(t, d.stmts.CreateDestination(ctx, otlp))

		dup := &domain.Destination{ProjectID: projectID, Name: "siem", Type: domain.DestinationTypeOTLP, URL: "https://x.example.com"}
		err := d.stmts.CreateDestination(ctx, dup)
		assert.True(t, errors.Is(err, new(database.UniqueError)), "names are unique in a project: %v", err)

		got, err := d.stmts.GetDestination(ctx, projectID, hook.ID)
		require.NoError(t, err)
		assert.Equal(t, "siem", got.Name)
		assert.Equal(t, domain.DestinationTypeWebhook, got.Type)
		assert.Equal(t, "sealed", got.EncryptedSecret)
		assert.Nil(t, got.Delivery.LastDeliveredAt)

		list, err := d.stmts.ListDestinations(ctx, projectID)
		require.NoError(t, err)
		require.Len(t, list, 2)
		assert.Equal(t, hook.ID, list[0].ID)
		assert.Empty(t, list[1].EncryptedSecret)

		// Both are due at once; a failing one waits for its next attempt and
		// a paused one is not due any more.
		now := time.Now().Add(time.Second)
		due, err := d.stmts.ListDueDestinations(ctx, now, 100)
		require.NoError(t, err)
		assert.Subset(t, destinationIDs(due), []string{hook.ID, otlp.ID})

		failing := got.Delivery
		failing.Failed(now, errors.New("502 Bad Gateway"))
		ok, err := d.stmts.UpdateDestinationDelivery(ctx, projectID, hook.ID, failing)
		require.NoError(t, err)
		assert.True(t, ok)
		due, err = d.stmts.ListDueDestinations(ctx, now, 100)
		require.NoError(t, err)
		assert.NotContains(t, destinationIDs(due), hook.ID)
		due, err = d.stmts.ListDueDestinations(ctx, failing.NextAttemptAt.Add(time.Millisecond), 100)
		require.NoError(t, err)
		assert.Contains(t, destinationIDs(due), hook.ID)

		got, err = d.stmts.GetDestination(ctx, projectID, hook.ID)
		require.NoError(t, err)
		assert.Equal(t, "502 Bad Gateway", got.Delivery.LastError)
		assert.Equal(t, 1, got.Delivery.Attempts)
		require.NotNil(t, got.Delivery.FailingSince)
		assert.WithinDuration(t, now, *got.Delivery.FailingSince, time.Millisecond)

		paused := got.Delivery
		paused.Failed(now.Add(domain.DestinationPauseAfter), errors.New("still down"))
		require.NotNil(t, paused.PausedAt)
		_, err = d.stmts.UpdateDestinationDelivery(ctx, projectID, hook.ID, paused)
		require.NoError(t, err)
		due, err = d.stmts.ListDueDestinations(ctx, now.Add(48*time.Hour), 100)
		require.NoError(t, err)
		assert.NotContains(t, destinationIDs(due), hook.ID)

		delivered := got.Delivery
		at := now.Add(time.Minute)
		delivered.Delivered(at, at.Add(-time.Second), "evt_last")
		_, err = d.stmts.UpdateDestinationDelivery(ctx, projectID, otlp.ID, delivered)
		require.NoError(t, err)
		got, err = d.stmts.GetDestination(ctx, projectID, otlp.ID)
		require.NoError(t, err)
		assert.Equal(t, "evt_last", got.Delivery.CursorEventID)
		assert.WithinDuration(t, at.Add(-time.Second), got.Delivery.CursorCreatedAt, time.Microsecond)
		assert.Nil(t, got.Delivery.FailingSince)

		removed, err := d.stmts.DeleteDestination(ctx, projectID, hook.ID)
		require.NoError(t, err)
		assert.True(t, removed)
		removed, err = d.stmts.DeleteDestination(ctx, projectID, hook.ID)
		require.NoError(t, err)
		assert.False(t, removed)
		_, err = d.stmts.GetDestination(ctx, projectID, hook.ID)
		assert.Error(t, err)
		ok, err = d.stmts.UpdateDestinationDelivery(ctx, projectID, hook.ID, delivered)
		require.NoError(t, err)
		assert.False(t, ok, "a delivery that finishes after a delete stores nothing")

		other, err := d.stmts.ListDestinations(ctx, ensureProject(t, d.stmts))
		require.NoError(t, err)
		assert.Empty(t, other)
	})
}

func destinationIDs(ds []*domain.Destination) []string {
	ids := make([]string, 0, len(ds))
	for _, d := range ds {
		ids = append(ids, d.ID)
	}
	return ids
}
