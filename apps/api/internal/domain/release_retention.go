package domain

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// MaxRetentionKeep caps how many earlier deployments a release retains, and so
// the length of every target's retained deployments.
const MaxRetentionKeep = 10

// ReleaseRetentionHandle is the handle of a release's retention settings in its
// content hash: a release has one set of them, as it has one branding.
const ReleaseRetentionHandle = "default"

// MaxRequestedReleaseLength bounds what a flow.requested_release_not_served event keeps of
// the X-Zitadel-Release header, which the caller controls.
const MaxRequestedReleaseLength = 128

// ReleaseRetention is a release's retention settings: how many earlier
// deployments each target retains, for flow starts that request their release,
// once it is deployed.
type ReleaseRetention struct {
	Keep int
}

// NewReleaseRetention validates keep.
func NewReleaseRetention(keep int) (*ReleaseRetention, error) {
	if keep < 0 || keep > MaxRetentionKeep {
		return nil, ErrReleaseInvalid(fmt.Sprintf("release retention keep must be between 0 and %d", MaxRetentionKeep), nil)
	}
	return &ReleaseRetention{Keep: keep}, nil
}

// RetentionKeep is how many earlier deployments the release retains; a release
// without retention settings retains none.
func (r *Release) RetentionKeep() int {
	if r == nil || r.Retention == nil {
		return 0
	}
	return r.Retention.Keep
}

// RetainedDeployment is an earlier deployment a flow start may request the
// release of, with the release it made live.
type RetainedDeployment struct {
	DeploymentID string
	ReleaseID    string
}

// NextRetainedDeployments is previous followed by its own retained deployments,
// cut to keep.
// It never reaches further back, so keep 0 is a permanent cut.
func NextRetainedDeployments(previous *OriginDeployment, keep int) []RetainedDeployment {
	if previous == nil || keep <= 0 {
		return nil
	}
	list := make([]RetainedDeployment, 0, min(keep, len(previous.RetainedDeployments)+1))
	list = append(list, RetainedDeployment{DeploymentID: previous.DeploymentID, ReleaseID: previous.ReleaseID})
	for _, retained := range previous.RetainedDeployments {
		if len(list) == keep {
			break
		}
		list = append(list, retained)
	}
	return list
}

// AssignRetainedDeployments sets each primary target's retained deployments
// from read, the newest row per origin of current. A preview target retains
// none: it always serves its newest deployment.
func (d *Deployment) AssignRetainedDeployments(read []OriginDeployment, current *Deployment, keep int) {
	if d.OriginKind != DeploymentOriginKindPrimary {
		for i := range d.Targets {
			d.Targets[i].RetainedDeployments = nil
		}
		return
	}
	byOrigin := make(map[string]*OriginDeployment, len(read))
	for i := range read {
		row := &read[i]
		if current == nil || row.DeploymentID != current.ID {
			continue
		}
		byOrigin[row.Origin] = row
	}
	for i := range d.Targets {
		d.Targets[i].RetainedDeployments = NextRetainedDeployments(byOrigin[d.Targets[i].Origin], keep)
	}
}

// ServingRequestedRelease is the deployment that serves a request for releaseID
// on origin: the newest deployment itself, or, on a primary target, the newest
// of that release among its retained deployments. A preview deployment serves
// only its own release, whatever was stored for it.
func (d *Deployment) ServingRequestedRelease(origin, releaseID string) (RetainedDeployment, bool) {
	if releaseID == "" {
		return RetainedDeployment{}, false
	}
	if d.ReleaseID == releaseID {
		return RetainedDeployment{DeploymentID: d.ID, ReleaseID: d.ReleaseID}, true
	}
	if d.OriginKind != DeploymentOriginKindPrimary {
		return RetainedDeployment{}, false
	}
	for _, target := range d.Targets {
		if target.Origin != origin {
			continue
		}
		for _, retained := range target.RetainedDeployments {
			if retained.ReleaseID == releaseID {
				return retained, true
			}
		}
	}
	return RetainedDeployment{}, false
}

// BoundRequestedRelease is what an event keeps of a caller's
// X-Zitadel-Release value: valid UTF-8, at most MaxRequestedReleaseLength
// bytes, cut on a rune boundary.
func BoundRequestedRelease(value string) string {
	value = strings.ToValidUTF8(value, "�")
	if len(value) <= MaxRequestedReleaseLength {
		return value
	}
	cut := MaxRequestedReleaseLength
	for cut > 0 && !utf8.RuneStart(value[cut]) {
		cut--
	}
	return value[:cut]
}
