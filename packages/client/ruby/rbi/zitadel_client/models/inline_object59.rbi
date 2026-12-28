# typed: true

module ZitadelClient::Models
  module InlineObject59
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AttAlreadyHandedOff)) }
    def self.as_att_already_handed_off(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.att_already_handed_off_variant?(arg0); end

    sig { params(arg0: AttAlreadyHandedOff).returns(AttAlreadyHandedOff) }
    def self.from_att_already_handed_off(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AttInvalidState)) }
    def self.as_att_invalid_state(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.att_invalid_state_variant?(arg0); end

    sig { params(arg0: AttInvalidState).returns(AttInvalidState) }
    def self.from_att_invalid_state(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AttNotCompleted)) }
    def self.as_att_not_completed(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.att_not_completed_variant?(arg0); end

    sig { params(arg0: AttNotCompleted).returns(AttNotCompleted) }
    def self.from_att_not_completed(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AttProofRejected)) }
    def self.as_att_proof_rejected(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.att_proof_rejected_variant?(arg0); end

    sig { params(arg0: AttProofRejected).returns(AttProofRejected) }
    def self.from_att_proof_rejected(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AttStaleChallenge)) }
    def self.as_att_stale_challenge(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.att_stale_challenge_variant?(arg0); end

    sig { params(arg0: AttStaleChallenge).returns(AttStaleChallenge) }
    def self.from_att_stale_challenge(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AttUnmetAuthenticationRequirements)) }
    def self.as_att_unmet_authentication_requirements(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.att_unmet_authentication_requirements_variant?(arg0); end

    sig { params(arg0: AttUnmetAuthenticationRequirements).returns(AttUnmetAuthenticationRequirements) }
    def self.from_att_unmet_authentication_requirements(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowRestartRequired)) }
    def self.as_flow_restart_required(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flow_restart_required_variant?(arg0); end

    sig { params(arg0: FlowRestartRequired).returns(FlowRestartRequired) }
    def self.from_flow_restart_required(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowSsoUserSchemaMismatch)) }
    def self.as_flow_sso_user_schema_mismatch(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flow_sso_user_schema_mismatch_variant?(arg0); end

    sig { params(arg0: FlowSsoUserSchemaMismatch).returns(FlowSsoUserSchemaMismatch) }
    def self.from_flow_sso_user_schema_mismatch(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ProjLastOwner)) }
    def self.as_proj_last_owner(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.proj_last_owner_variant?(arg0); end

    sig { params(arg0: ProjLastOwner).returns(ProjLastOwner) }
    def self.from_proj_last_owner(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(RelNotDeployed)) }
    def self.as_rel_not_deployed(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.rel_not_deployed_variant?(arg0); end

    sig { params(arg0: RelNotDeployed).returns(RelNotDeployed) }
    def self.from_rel_not_deployed(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(RelRevoked)) }
    def self.as_rel_revoked(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.rel_revoked_variant?(arg0); end

    sig { params(arg0: RelRevoked).returns(RelRevoked) }
    def self.from_rel_revoked(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(TeamLastAdmin)) }
    def self.as_team_last_admin(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.team_last_admin_variant?(arg0); end

    sig { params(arg0: TeamLastAdmin).returns(TeamLastAdmin) }
    def self.from_team_last_admin(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserAlreadyExists)) }
    def self.as_user_already_exists(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_already_exists_variant?(arg0); end

    sig { params(arg0: UserAlreadyExists).returns(UserAlreadyExists) }
    def self.from_user_already_exists(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserConflict)) }
    def self.as_user_conflict(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_conflict_variant?(arg0); end

    sig { params(arg0: UserConflict).returns(UserConflict) }
    def self.from_user_conflict(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserLastSignInMethod)) }
    def self.as_user_last_sign_in_method(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_last_sign_in_method_variant?(arg0); end

    sig { params(arg0: UserLastSignInMethod).returns(UserLastSignInMethod) }
    def self.from_user_last_sign_in_method(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
