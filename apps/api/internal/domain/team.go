package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

const (
	PrefixTeam ResourcePrefix = "team"
)

// TeamStatus is the lifecycle state of a team within a project.
type TeamStatus string

const (
	TeamStatusActive       TeamStatus = "active"
	TeamStatusDeactivated  TeamStatus = "deactivated"
	TeamStatusPendingPurge TeamStatus = "pending_purge"
)

func (s TeamStatus) String() string { return string(s) }

// TeamNameMaxLength bounds the name in characters.
const TeamNameMaxLength = 200

func ErrTeamNameInvalid() Error {
	return newError(PrefixTeam.ErrorCodePrefix("name_invalid"), "The team name is invalid. Expected a non-empty string of at most 200 characters.", nil, nil)
}

func ErrTeamAlreadyExists() Error {
	return newError(PrefixTeam.ErrorCodePrefix("already_exists"), "a team with this name already exists in the project", nil, nil)
}

func ErrTeamNotFound() Error {
	return newError(PrefixTeam.ErrorCodePrefix("team_not_found"), "team not found", nil, nil)
}

func ErrTeamProjectNotFound() Error {
	return newError(PrefixTeam.ErrorCodePrefix("project_not_found"), "project not found", nil, nil)
}

func ErrTeamPermissionDenied() Error {
	return newError(PrefixTeam.ErrorCodePrefix("permission_denied"), "the team management API requires the project secret", nil, nil)
}

// ErrTeamUserNotActive refuses to add a user who is not active to a team.
func ErrTeamUserNotActive() Error {
	return newError(PrefixTeam.ErrorCodePrefix("user_not_active"), "The user is not active, so they cannot be added to the team.", nil, nil)
}

// ErrTeamMemberNotFound refuses to give a team role to a user who is not an
// active member of the team (ADR 099 §1: a team's roles go with membership).
func ErrTeamMemberNotFound() Error {
	return newError(PrefixTeam.ErrorCodePrefix("member_not_found"), "The user is not an active member of the team. Add them to the team first.", nil, nil)
}

// ErrTeamRoleNotFound answers a read of the role of a member who holds none
// on the team: membership alone gives nothing (ADR 099 §2).
func ErrTeamRoleNotFound() Error {
	return newError(PrefixTeam.ErrorCodePrefix("role_not_found"), "The user holds no role on the team.", nil, nil)
}

// ErrTeamLastAdmin refuses taking team.admin from the team's last active
// admin, by a role change or by removing them, so every team keeps someone
// who manages it. The last active member may still leave.
func ErrTeamLastAdmin() Error {
	return newError(PrefixTeam.ErrorCodePrefix("last_admin"), "This user is the team's last active admin. Make another member the team's admin, then try again.", nil, nil)
}

// ErrTeamAdminRequired refuses having a team hold a project (a create or a
// claim that names it, ADR 054 §7) for a caller who is an active member of
// the team but not its admin: only a team's admins may add to what it holds
// (ADR 099 §2). A caller who is no member of the team is answered
// [ErrTeamNotFound] instead (TeamNotHoldableMessage), so nobody learns of a team they cannot see.
func ErrTeamAdminRequired() Error {
	return newError(PrefixTeam.ErrorCodePrefix("admin_required"), "Only an admin of the team may have it hold a project. Ask one of its admins to make you an admin of it, or name another team.", nil, nil)
}

// TeamNotHoldableMessage is the message of [ErrTeamNotFound] for a team
// named to hold a project that is not an active team of the platform the
// caller sees (ADR 054 §7): missing, of another project, deactivated, or one
// they neither belong to nor hold a role on, which all answer alike.
const TeamNotHoldableMessage = "The platform has no active team of this id that you belong to. List yours with listMyPlatformTeams (GET /platform/users/me/teams)."

// ErrTeamOwnsProject refuses to deactivate a team that still owns a project.
// No API operation releases that ownership yet (recovery is zitadel/nextgen#1261).
func ErrTeamOwnsProject() Error {
	return newError(PrefixTeam.ErrorCodePrefix("owns_project"), "the team still owns a project and cannot be deactivated while it does", nil, nil)
}

// HoldableTeam is a team of the platform a person is an active member of,
// as a create or a claim that names a team to hold its project weighs it
// (ADR 054 §7): only an active team is one, whether the person admins it,
// and the cell its projects go to when the create names none.
type HoldableTeam struct {
	ID    string
	Admin bool
	// DefaultResidency is the team's default residency, empty for the
	// platform's built-in cell.
	DefaultResidency string
}

// ChooseTeamToHold is teamID among teams, the holdable teams of the person
// who names it, when they admin it. A team that is not among them is
// [ErrTeamNotFound] (TeamNotHoldableMessage) whatever the reason (missing, of another project,
// deactivated, or not theirs), so the answer reveals no team the person
// cannot see; one they belong to without admin is [ErrTeamAdminRequired].
// The platform (when it records the team as holding the project) and a cell
// (before it creates the project in the team's residency) decide with it,
// so both answer alike.
func ChooseTeamToHold(teams []HoldableTeam, teamID string) (HoldableTeam, error) {
	for _, team := range teams {
		if team.ID != teamID {
			continue
		}
		if !team.Admin {
			return HoldableTeam{}, ErrTeamAdminRequired()
		}
		return team, nil
	}
	return HoldableTeam{}, ErrTeamNotFound().WithMessage(TeamNotHoldableMessage)
}

// Team represents the object defined [here](https://github.com/zitadel/nextgen/blob/main/docs/design/api/resource-map.md#teams)
// It is hardly ever modified but read a lot therefore it should be stored in global tables.
type Team struct {
	// ProjectID links to [Project].
	ProjectID string
	// ID is the unique identifier for the team within the project.
	ID        string
	Name      string
	Status    TeamStatus
	CreatedAt time.Time
	UpdatedAt time.Time
	// PersonalOwnerUserID is the user sign-in made the team for, as their
	// personal team; empty for every other team. Only provisioning sets it,
	// when it creates the team (or adopts one made before teams recorded
	// their owner), and nothing changes it after: a personal team is the team
	// made for its user, whatever roles anyone holds on it. Team reads carry
	// it.
	PersonalOwnerUserID string
	// DefaultResidency is the cell a project the team comes to hold on
	// create goes to when the create names no residency (ADR 103 §11):
	// empty for the platform's built-in cell. Only a team of the platform
	// project has one.
	DefaultResidency string
}

func NewTeam(projectID, name string) (*Team, error) {
	name, err := ValidateTeamName(name)
	if err != nil {
		return nil, err
	}

	return &Team{
		ProjectID: projectID,
		Name:      name,
	}, nil
}

// ValidateTeamName returns the trimmed name, or ErrTeamNameInvalid when it is
// empty or longer than TeamNameMaxLength.
func ValidateTeamName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > TeamNameMaxLength {
		return "", ErrTeamNameInvalid()
	}
	return name, nil
}

// TeamField enumerates the fields of Team which can be used for filtering and ordering.
type TeamField uint8

const (
	TeamFieldUnspecified TeamField = iota
	TeamFieldProjectID
	TeamFieldID
	TeamFieldName
	TeamFieldStatus
	TeamFieldCreatedAt
	TeamFieldUpdatedAt
)
