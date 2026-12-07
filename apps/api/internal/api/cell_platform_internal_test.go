package api

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
)

// fakePlatformData is a cell's platform reader with a fixed source, an
// unlimited rate and a negative cache of its own.
type fakePlatformData struct {
	src        cell.PlatformSource
	neg        map[string]bool
	epoch      time.Time
	overBudget bool
}

func (f *fakePlatformData) Source(context.Context) cell.PlatformSource { return f.src }
func (f *fakePlatformData) Confirm(_ cell.ConfirmKind, key string) cell.ConfirmVerdict {
	switch {
	case f.neg[key]:
		return cell.ConfirmKnownNegative
	case f.overBudget:
		return cell.ConfirmOverBudget
	}
	return cell.ConfirmAsk
}
func (f *fakePlatformData) ConfirmedNegative(key string)      { f.neg[key] = true }
func (f *fakePlatformData) EpochAt(context.Context) time.Time { return f.epoch }

// A credential the copy refuses is looked at once more on the primary; the
// primary's answer wins, its refusal is remembered, and a primary that cannot
// answer makes it 503, never 401. A copy that cannot be read is skipped.
// Past the fail-closed line no side is asked.
func TestCellPlatformConfirmsARefusalOnThePrimary(t *testing.T) {
	ctx := context.Background()
	pf := &fakePlatformData{neg: map[string]bool{}}
	cp := &CellPlatform{platform: pf, platformProjectID: "proj_platform"}
	var asked []string
	verify := func(replica, primary error) func(CellPlatformSide) (string, error) {
		return func(side CellPlatformSide) (string, error) {
			if side.Tokens == nil {
				asked = append(asked, "replica")
				return "replica", replica
			}
			asked = append(asked, "primary")
			return "primary", primary
		}
	}
	cp.primary = CellPlatformSide{Tokens: cellPlatformTokens{}}

	got, err := cellPlatformCheck(ctx, cp, "fresh", verify(domain.ErrInvalidToken(), nil))
	assert.NoError(t, err, "a session made a moment ago is found on the primary")
	assert.Equal(t, "primary", got)
	assert.Equal(t, []string{"replica", "primary"}, asked)

	asked = nil
	_, err = cellPlatformCheck(ctx, cp, "gone", verify(domain.ErrTokenRevoked(), domain.ErrTokenRevoked()))
	assert.True(t, isRejectedToken(err))
	_, err = cellPlatformCheck(ctx, cp, "gone", verify(domain.ErrTokenRevoked(), nil))
	assert.True(t, isRejectedToken(err), "the primary's no is remembered")
	assert.Equal(t, []string{"replica", "primary", "replica"}, asked)

	asked = nil
	_, err = cellPlatformCheck(ctx, cp, "moving", verify(domain.ErrInvalidToken(), errors.New("primary unreachable")))
	assert.False(t, isRejectedToken(err), "a refusal the primary could not confirm is no refusal (a false 401 signs the console out)")
	assert.True(t, errors.Is(err, domain.ErrUnavailable()), "it answers 503, which clients retry")

	asked = nil
	got, err = cellPlatformCheck(ctx, cp, "restarting", verify(domain.ErrUnavailable(), nil))
	assert.NoError(t, err, "a copy that cannot be read is read on the primary")
	assert.Equal(t, "primary", got)
	assert.Equal(t, []string{"replica", "primary"}, asked)

	pf.overBudget = true
	asked = nil
	_, err = cellPlatformCheck(ctx, cp, "flooded", verify(domain.ErrInvalidToken(), nil))
	assert.True(t, errors.Is(err, domain.ErrUnavailable()), "past the rate of second looks a refusal is 503, never a false 401")
	assert.Equal(t, []string{"replica"}, asked)
	pf.overBudget = false

	pf.src = cell.PlatformSource{FailClosed: true}
	asked = nil
	_, err = cellPlatformCheck(ctx, cp, "any", verify(nil, nil))
	assert.True(t, errors.Is(err, domain.ErrUnavailable()))
	assert.Empty(t, asked)

	pf.src = cell.PlatformSource{Primary: true}
	asked = nil
	_, err = cellPlatformCheck(ctx, cp, "stale", verify(nil, domain.ErrInvalidToken()))
	assert.True(t, isRejectedToken(err))
	assert.Equal(t, []string{"primary"}, asked, "a stale copy is not read at all")
}

// A platform credential issued before the platform epoch was last raised is
// refused; a project's own and one without a creation time are not.
func TestCellPlatformEpochRefusesOlderPlatformCredentials(t *testing.T) {
	ctx := context.Background()
	epoch := time.Now().Add(-time.Minute)
	cp := &CellPlatform{platform: &fakePlatformData{epoch: epoch}, platformProjectID: "proj_platform"}
	assert.True(t, cp.beforeEpoch(ctx, &domain.Token{ProjectID: "proj_platform", CreatedAt: epoch.Add(-time.Second)}))
	assert.False(t, cp.beforeEpoch(ctx, &domain.Token{ProjectID: "proj_platform", CreatedAt: epoch.Add(time.Second)}))
	assert.False(t, cp.beforeEpoch(ctx, &domain.Token{ProjectID: "proj_other", CreatedAt: epoch.Add(-time.Second)}))
	assert.False(t, cp.beforeEpoch(ctx, &domain.Token{ProjectID: "proj_platform"}))
	never := &CellPlatform{platform: &fakePlatformData{epoch: time.Unix(0, 0)}, platformProjectID: "proj_platform"}
	assert.False(t, never.beforeEpoch(ctx, &domain.Token{ProjectID: "proj_platform", CreatedAt: epoch}), "an epoch never raised refuses nothing")
}
