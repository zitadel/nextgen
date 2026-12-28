# typed: true

module ZitadelClient::Models
  module EvaluatePolicyRequest
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ClientAdmitEvaluateRequest)) }
    def self.as_client_admit_evaluate_request(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.client_admit_evaluate_request_variant?(arg0); end

    sig { params(arg0: ClientAdmitEvaluateRequest).returns(ClientAdmitEvaluateRequest) }
    def self.from_client_admit_evaluate_request(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PasswordSetEvaluateRequest)) }
    def self.as_password_set_evaluate_request(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.password_set_evaluate_request_variant?(arg0); end

    sig { params(arg0: PasswordSetEvaluateRequest).returns(PasswordSetEvaluateRequest) }
    def self.from_password_set_evaluate_request(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserCreateEvaluateRequest)) }
    def self.as_user_create_evaluate_request(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_create_evaluate_request_variant?(arg0); end

    sig { params(arg0: UserCreateEvaluateRequest).returns(UserCreateEvaluateRequest) }
    def self.from_user_create_evaluate_request(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthenticationEvaluateRequest)) }
    def self.as_authentication_evaluate_request(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.authentication_evaluate_request_variant?(arg0); end

    sig { params(arg0: AuthenticationEvaluateRequest).returns(AuthenticationEvaluateRequest) }
    def self.from_authentication_evaluate_request(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
