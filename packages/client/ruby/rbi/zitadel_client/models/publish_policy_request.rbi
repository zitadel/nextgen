# typed: true

module ZitadelClient::Models
  module PublishPolicyRequest
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthenticationPolicyInput)) }
    def self.as_authentication_policy_input(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.authentication_policy_input_variant?(arg0); end

    sig { params(arg0: AuthenticationPolicyInput).returns(AuthenticationPolicyInput) }
    def self.from_authentication_policy_input(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ClientAdmitPolicyInput)) }
    def self.as_client_admit_policy_input(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.client_admit_policy_input_variant?(arg0); end

    sig { params(arg0: ClientAdmitPolicyInput).returns(ClientAdmitPolicyInput) }
    def self.from_client_admit_policy_input(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FactorEnrollmentPolicyInput)) }
    def self.as_factor_enrollment_policy_input(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.factor_enrollment_policy_input_variant?(arg0); end

    sig { params(arg0: FactorEnrollmentPolicyInput).returns(FactorEnrollmentPolicyInput) }
    def self.from_factor_enrollment_policy_input(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PasswordSetPolicyInput)) }
    def self.as_password_set_policy_input(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.password_set_policy_input_variant?(arg0); end

    sig { params(arg0: PasswordSetPolicyInput).returns(PasswordSetPolicyInput) }
    def self.from_password_set_policy_input(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserCreatePolicyInput)) }
    def self.as_user_create_policy_input(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_create_policy_input_variant?(arg0); end

    sig { params(arg0: UserCreatePolicyInput).returns(UserCreatePolicyInput) }
    def self.from_user_create_policy_input(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
