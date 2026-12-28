# typed: true

module ZitadelClient::Models
  module InlineObject54
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AttInvalidRequest)) }
    def self.as_att_invalid_request(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.att_invalid_request_variant?(arg0); end

    sig { params(arg0: AttInvalidRequest).returns(AttInvalidRequest) }
    def self.from_att_invalid_request(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(EvtInvalid)) }
    def self.as_evt_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.evt_invalid_variant?(arg0); end

    sig { params(arg0: EvtInvalid).returns(EvtInvalid) }
    def self.from_evt_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowAuthRequestInvalid)) }
    def self.as_flow_auth_request_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flow_auth_request_invalid_variant?(arg0); end

    sig { params(arg0: FlowAuthRequestInvalid).returns(FlowAuthRequestInvalid) }
    def self.from_flow_auth_request_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowConsentScopesInvalid)) }
    def self.as_flow_consent_scopes_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flow_consent_scopes_invalid_variant?(arg0); end

    sig { params(arg0: FlowConsentScopesInvalid).returns(FlowConsentScopesInvalid) }
    def self.from_flow_consent_scopes_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowInvalidAction)) }
    def self.as_flow_invalid_action(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flow_invalid_action_variant?(arg0); end

    sig { params(arg0: FlowInvalidAction).returns(FlowInvalidAction) }
    def self.from_flow_invalid_action(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowUnsupported)) }
    def self.as_flow_unsupported(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flow_unsupported_variant?(arg0); end

    sig { params(arg0: FlowUnsupported).returns(FlowUnsupported) }
    def self.from_flow_unsupported(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ReqInvalid)) }
    def self.as_req_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.req_invalid_variant?(arg0); end

    sig { params(arg0: ReqInvalid).returns(ReqInvalid) }
    def self.from_req_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserInvalid)) }
    def self.as_user_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_invalid_variant?(arg0); end

    sig { params(arg0: UserInvalid).returns(UserInvalid) }
    def self.from_user_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserPasswordEmpty)) }
    def self.as_user_password_empty(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_password_empty_variant?(arg0); end

    sig { params(arg0: UserPasswordEmpty).returns(UserPasswordEmpty) }
    def self.from_user_password_empty(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserPasswordPolicyViolation)) }
    def self.as_user_password_policy_violation(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_password_policy_violation_variant?(arg0); end

    sig { params(arg0: UserPasswordPolicyViolation).returns(UserPasswordPolicyViolation) }
    def self.from_user_password_policy_violation(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserPasswordTooLong)) }
    def self.as_user_password_too_long(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_password_too_long_variant?(arg0); end

    sig { params(arg0: UserPasswordTooLong).returns(UserPasswordTooLong) }
    def self.from_user_password_too_long(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
