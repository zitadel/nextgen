# typed: true

module ZitadelClient::Models
  module InlineObject29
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

    sig { params(arg0: T.untyped).returns(T.nilable(UserPasskeysNotEnabled)) }
    def self.as_user_passkeys_not_enabled(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_passkeys_not_enabled_variant?(arg0); end

    sig { params(arg0: UserPasskeysNotEnabled).returns(UserPasskeysNotEnabled) }
    def self.from_user_passkeys_not_enabled(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
