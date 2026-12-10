package domain

import "time"

// PrefixAuthorizationModel is the ID namespace of an authorization model
// revision (azm_<opaque>), the resource a login config pins under
// `kind: authorization`, and the error-code prefix of the model
// (azm.invalid). docs/design/api/on-ramp.md §5.
const PrefixAuthorizationModel ResourcePrefix = "azm"

// PrefixRelation is the error-code prefix of the relations operations
// (rln.invalid). A relation has no minted id: it is its object, relation and
// subject.
const PrefixRelation ResourcePrefix = "rln"

// ReleaseAuthorizationHandle is the handle every authorization pointer
// carries: a project has one model.
const ReleaseAuthorizationHandle = "default"

// MaxRelationChanges caps the writes and deletes of one writeRelations call.
const MaxRelationChanges = 100

// AuthorizationModel is one immutable revision of a project's authorization
// model: the OpenFGA DSL the login config carries under `authorization`.
type AuthorizationModel struct {
	ProjectID string
	ID        string
	Model     string
	CreatedAt time.Time
}

// RelationTuple is one stored relation: subject holds relation on object.
// SubjectRelation is "member" for the members of a team, else empty.
type RelationTuple struct {
	ProjectID       string
	ObjectType      string
	ObjectID        string
	Relation        string
	SubjectType     string
	SubjectID       string
	SubjectRelation string
	CreatedAt       time.Time
}

// Object is the tuple's object as the API writes it, type:id.
func (r RelationTuple) Object() string { return r.ObjectType + ":" + r.ObjectID }

// Subject is the tuple's subject as the API writes it.
func (r RelationTuple) Subject() string {
	if r.SubjectRelation != "" {
		return r.SubjectType + ":" + r.SubjectID + "#" + r.SubjectRelation
	}
	return r.SubjectType + ":" + r.SubjectID
}

// RelationFilter narrows a relations query; an empty field matches all.
type RelationFilter struct {
	ObjectType      string
	ObjectID        string
	Relation        string
	SubjectType     string
	SubjectID       string
	SubjectRelation string
	// After is the keyset cursor: the last tuple of the page before.
	After *RelationTuple
	Limit int
}

// AuthorizationModelRefusal is one reason a model is refused, with where it
// sits in the DSL; azm.invalid lists them under details.
type AuthorizationModelRefusal struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Line     int    `json:"line,omitempty"`
	Column   int    `json:"column,omitempty"`
	Type     string `json:"type,omitempty"`
	Relation string `json:"relation,omitempty"`
}

// AuthorizationModelInvalidDetails are the details of azm.invalid.
type AuthorizationModelInvalidDetails struct {
	Refusals []AuthorizationModelRefusal `json:"refusals"`
}

// AuthorizationModelInUse is one type or relation a model change removes
// while stored relations use it.
type AuthorizationModelInUse struct {
	Type      string `json:"type"`
	Relation  string `json:"relation,omitempty"`
	Relations int    `json:"relations"`
}

// AuthorizationModelInUseDetails are the details of azm.in_use.
type AuthorizationModelInUseDetails struct {
	InUse []AuthorizationModelInUse `json:"in_use"`
}

// RelationInvalidDetails are the details of rln.invalid: why, and for
// writeRelations which write or delete, counted over writes then deletes,
// was refused.
type RelationInvalidDetails struct {
	Reason string `json:"reason"`
	Index  *int   `json:"index,omitempty"`
}

// ErrAuthorizationModelInvalid: the model does not parse or does not fit the
// profile; details list every refusal with its line and column.
func ErrAuthorizationModelInvalid(details AuthorizationModelInvalidDetails) Error {
	return newError(PrefixAuthorizationModel.ErrorCodePrefix("invalid"),
		"authorization model: refused, see details.refusals for each construct and where it is", details, nil)
}

// ErrAuthorizationModelInUse: the change removes a type or relation that
// stored relations still use. Delete them with writeRelations first.
func ErrAuthorizationModelInUse(details AuthorizationModelInUseDetails) Error {
	return newError(PrefixAuthorizationModel.ErrorCodePrefix("in_use"),
		"authorization model: the change removes types or relations that stored relations use; delete those relations first", details, nil)
}

func ErrAuthorizationModelNotFound() Error {
	return newError(PrefixAuthorizationModel.ErrorCodePrefix("not_found"), "authorization model: not found", nil, nil)
}

func ErrAuthorizationModelPermissionDenied() Error {
	return newError(PrefixAuthorizationModel.ErrorCodePrefix("permission_denied"),
		"authorization model: requires a token bound to the project with authorization.read or authorization.write", nil, nil)
}

// ErrRelationInvalid: a relation the request names is malformed, or the
// model does not admit it.
func ErrRelationInvalid(details RelationInvalidDetails) Error {
	return newError(PrefixRelation.ErrorCodePrefix("invalid"),
		"relations: the request does not fit the model, or names a malformed object or subject; see details.reason", details, nil)
}

// ErrRelationNoModel: the project's login config carries no authorization
// model, so there is nothing to write relations against or check.
func ErrRelationNoModel() Error {
	return newError(PrefixRelation.ErrorCodePrefix("no_model"),
		"relations: the project has no authorization model: set authorization.model with applyLoginConfig", nil, nil)
}

func ErrRelationPermissionDenied() Error {
	return newError(PrefixRelation.ErrorCodePrefix("permission_denied"),
		"relations: requires a token bound to the project with authorization.read or authorization.write", nil, nil)
}

// ErrRelationNotFound answers a relations call for a project the caller
// cannot see.
func ErrRelationNotFound() Error {
	return newError(PrefixRelation.ErrorCodePrefix("not_found"), "relations: project not found", nil, nil)
}

// ErrRelationCheckTooComplex: a check would read more than its cap.
func ErrRelationCheckTooComplex() Error {
	return newError(PrefixRelation.ErrorCodePrefix("too_complex"),
		"relations: the check reads too many relations; follow fewer objects per tuple-to-userset step", nil, nil)
}
