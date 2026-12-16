package domain

import "time"

// UserPasskeyUpdate is one change to a passkey row. A storage dialect applies
// each update in the order given, and rejects an update type it does not know.
type UserPasskeyUpdate interface {
	userPasskeyUpdate()
}

// UserPasskeyAttestationTypeUpdate sets the attestation type the passkey was
// registered with.
type UserPasskeyAttestationTypeUpdate struct {
	AttestationType string
}

func (*UserPasskeyAttestationTypeUpdate) userPasskeyUpdate() {}

// UserPasskeyTransportsUpdate replaces the transports the authenticator reported.
type UserPasskeyTransportsUpdate struct {
	Transports []string
}

func (*UserPasskeyTransportsUpdate) userPasskeyUpdate() {}

// UserPasskeySignCountUpdate sets the signature counter the authenticator last
// reported.
type UserPasskeySignCountUpdate struct {
	SignCount int64
}

func (*UserPasskeySignCountUpdate) userPasskeyUpdate() {}

// UserPasskeyBackupEligibleUpdate sets whether the authenticator can back up the
// credential.
type UserPasskeyBackupEligibleUpdate struct {
	BackupEligible bool
}

func (*UserPasskeyBackupEligibleUpdate) userPasskeyUpdate() {}

// UserPasskeyBackupStateUpdate sets whether the credential is currently backed up.
type UserPasskeyBackupStateUpdate struct {
	BackupState bool
}

func (*UserPasskeyBackupStateUpdate) userPasskeyUpdate() {}

// UserPasskeyVerifiedAtUpdate sets the time the passkey was last verified by the
// user.
type UserPasskeyVerifiedAtUpdate struct {
	VerifiedAt time.Time
}

func (*UserPasskeyVerifiedAtUpdate) userPasskeyUpdate() {}

// UserPasskeyLastUsedAtUpdate sets the time the passkey last signed the user in.
type UserPasskeyLastUsedAtUpdate struct {
	LastUsedAt time.Time
}

func (*UserPasskeyLastUsedAtUpdate) userPasskeyUpdate() {}

// UserPasskeyNameUpdate renames the passkey.
type UserPasskeyNameUpdate struct {
	Name string
}

func (*UserPasskeyNameUpdate) userPasskeyUpdate() {}
