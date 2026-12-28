# typed: true

module ZitadelClient::Models
  module InlineObject66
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

    sig { params(arg0: T.untyped).returns(T.nilable(RelNoDefault)) }
    def self.as_rel_no_default(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.rel_no_default_variant?(arg0); end

    sig { params(arg0: RelNoDefault).returns(RelNoDefault) }
    def self.from_rel_no_default(arg0); end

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

    sig { params(arg0: T.untyped).returns(T.nilable(SignUpCaptchaNotConfigured)) }
    def self.as_sign_up_captcha_not_configured(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sign_up_captcha_not_configured_variant?(arg0); end

    sig { params(arg0: SignUpCaptchaNotConfigured).returns(SignUpCaptchaNotConfigured) }
    def self.from_sign_up_captcha_not_configured(arg0); end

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

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
