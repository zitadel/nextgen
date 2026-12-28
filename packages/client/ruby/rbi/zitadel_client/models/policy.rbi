# typed: true

module ZitadelClient::Models
  module Policy
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthenticationPolicy)) }
    def self.as_authentication_policy(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.authentication_policy_variant?(arg0); end

    sig { params(arg0: AuthenticationPolicy).returns(AuthenticationPolicy) }
    def self.from_authentication_policy(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ClientAdmitPolicy)) }
    def self.as_client_admit_policy(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.client_admit_policy_variant?(arg0); end

    sig { params(arg0: ClientAdmitPolicy).returns(ClientAdmitPolicy) }
    def self.from_client_admit_policy(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FactorEnrollmentPolicy)) }
    def self.as_factor_enrollment_policy(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.factor_enrollment_policy_variant?(arg0); end

    sig { params(arg0: FactorEnrollmentPolicy).returns(FactorEnrollmentPolicy) }
    def self.from_factor_enrollment_policy(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PasswordSetPolicy)) }
    def self.as_password_set_policy(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.password_set_policy_variant?(arg0); end

    sig { params(arg0: PasswordSetPolicy).returns(PasswordSetPolicy) }
    def self.from_password_set_policy(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserCreatePolicy)) }
    def self.as_user_create_policy(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_create_policy_variant?(arg0); end

    sig { params(arg0: UserCreatePolicy).returns(UserCreatePolicy) }
    def self.from_user_create_policy(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
