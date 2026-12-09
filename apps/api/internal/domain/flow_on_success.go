package domain

// FlowOnSuccessSpec declares what a [FlowOnSuccess] mutation needs and how
// the step that runs it behaves. The validator and the flow engine both read it.
type FlowOnSuccessSpec struct {
	// Manifest lists the credential kinds the mutation establishes; each must
	// be collected on the step or upstream.
	Manifest []FlowFieldChallenge
	// Requires lists proof kinds that must already be collected on the step or
	// upstream before the mutation may run. Distinct from Manifest: these are
	// not credentials the mutation establishes (e.g. invitation redeem for
	// invite-only reset_credential).
	Requires []FlowFieldChallenge
	// SpendsSignupProof marks a mutation that creates a user from the submitted
	// values: the step announces the sign-up gate and its submission carries the proof.
	SpendsSignupProof bool
	// ProviderIdentity marks a step whose values describe the identity an
	// external provider returned, not a sign-in.
	ProviderIdentity bool
}

// flowOnSuccessSpecs holds one declaration per [FlowOnSuccess] value.
var flowOnSuccessSpecs = map[FlowOnSuccess]FlowOnSuccessSpec{
	FlowOnSuccessCreateUser: {
		Manifest:          []FlowFieldChallenge{FlowFieldChallengeIdentifier, FlowFieldChallengePassword},
		SpendsSignupProof: true,
	},
	FlowOnSuccessCreateUserWithSso: {
		ProviderIdentity: true,
	},
	// Invite-only until recovery ships its own proof: password on the step,
	// invitation redeem upstream (publish-time Requires catches a broken def).
	FlowOnSuccessResetCredential: {
		Manifest: []FlowFieldChallenge{FlowFieldChallengePassword},
		Requires: []FlowFieldChallenge{FlowFieldChallengeInvitation},
	},
}

// OnSuccessSpec returns the declaration of the step's on_success mutation,
// or the zero spec when the step runs none.
func (s *FlowDefinitionStep) OnSuccessSpec() FlowOnSuccessSpec {
	if s.OnSuccess == nil {
		return FlowOnSuccessSpec{}
	}
	return flowOnSuccessSpecs[*s.OnSuccess]
}
