package domain

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// MaxPinningKeep caps how many earlier deployments a release keeps for pins,
// and so the length of every target's pin list.
const MaxPinningKeep = 10

// ReleasePinningHandle is the handle of a release's pinning settings in its
// content hash: a release has one set of them, as it has one branding.
const ReleasePinningHandle = "default"

// MaxRequestedReleaseLength bounds what a flow.pin_not_served event keeps of
// the X-Zitadel-Release header, which the caller controls.
const MaxRequestedReleaseLength = 128

// ReleasePinning is a release's pinning settings: how many earlier
// deployments on each target a pin may still reach once it is deployed.
type ReleasePinning struct {
	Keep int
}

// NewReleasePinning validates keep, where nil means 0.
func NewReleasePinning(keep *int) (*ReleasePinning, error) {
	pinning := &ReleasePinning{}
	if keep != nil {
		pinning.Keep = *keep
	}
	if pinning.Keep < 0 || pinning.Keep > MaxPinningKeep {
		return nil, ErrReleaseInvalid(fmt.Sprintf("pinning keep must be between 0 and %d", MaxPinningKeep), nil)
	}
	return pinning, nil
}

// PinningKeep is how many earlier deployments the release keeps for pins; a
// release without pinning settings keeps none.
func (r *Release) PinningKeep() int {
	if r == nil || r.Pinning == nil {
		return 0
	}
	return r.Pinning.Keep
}

// DeploymentPin is an earlier deployment a pin may reach, with the release it
// made live.
type DeploymentPin struct {
	DeploymentID string
	ReleaseID    string
}

// NextPinList is previous followed by its own pin list, cut to keep.
// It never reaches further back, so keep 0 is a permanent cut.
func NextPinList(previous *OriginDeployment, keep int) []DeploymentPin {
	if previous == nil || keep <= 0 {
		return nil
	}
	list := make([]DeploymentPin, 0, min(keep, len(previous.PinList)+1))
	list = append(list, DeploymentPin{DeploymentID: previous.DeploymentID, ReleaseID: previous.ReleaseID})
	for _, pin := range previous.PinList {
		if len(list) == keep {
			break
		}
		list = append(list, pin)
	}
	return list
}

// AssignPinLists sets each target's pin list from read, the newest row per
// origin; a primary target counts only a row of current.
func (d *Deployment) AssignPinLists(read []OriginDeployment, current *Deployment, keep int) {
	byOrigin := make(map[string]*OriginDeployment, len(read))
	for i := range read {
		row := &read[i]
		if d.OriginKind == DeploymentOriginKindPrimary && (current == nil || row.DeploymentID != current.ID) {
			continue
		}
		byOrigin[row.Origin] = row
	}
	for i := range d.Targets {
		d.Targets[i].PinList = NextPinList(byOrigin[d.Targets[i].Origin], keep)
	}
}

// ServingPin is the deployment that serves a pin to releaseID on origin: the
// newest deployment itself, or the newest of that release on its pin list.
func (d *Deployment) ServingPin(origin, releaseID string) (DeploymentPin, bool) {
	if releaseID == "" {
		return DeploymentPin{}, false
	}
	if d.ReleaseID == releaseID {
		return DeploymentPin{DeploymentID: d.ID, ReleaseID: d.ReleaseID}, true
	}
	for _, target := range d.Targets {
		if target.Origin != origin {
			continue
		}
		for _, pin := range target.PinList {
			if pin.ReleaseID == releaseID {
				return pin, true
			}
		}
	}
	return DeploymentPin{}, false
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
