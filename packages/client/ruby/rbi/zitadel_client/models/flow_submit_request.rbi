# typed: true

module ZitadelClient::Models
  class FlowSubmitRequest < Dry::Struct
    ATTRIBUTE_MAP = T.let(T.unsafe(nil), T::Hash[Symbol, String])
    JSON_KEY_MAP = T.let(T.unsafe(nil), T::Hash[String, Symbol])
    OPENAPI_TYPES = T.let(T.unsafe(nil), T::Hash[Symbol, String])
    OPENAPI_FORMATS = T.let(T.unsafe(nil), T::Hash[Symbol, String])
    REQUIRED_NULLABLE = T.let(T.unsafe(nil), T::Hash[Symbol, T::Boolean])
    PASSWORD_ATTRIBUTES = T.let(T.unsafe(nil), T::Hash[Symbol, T::Boolean])

    sig { returns(String) }
    def inspect; end

    sig { returns(String) }
    def to_s; end

    sig { params(kwargs: T.untyped).returns(FlowSubmitRequest) }
    def with(**kwargs); end

    sig { returns(T.nilable(String)) }
    attr_reader :session_token

    sig { returns(String) }
    attr_reader :action

    sig { returns(T.nilable(T::Hash[String, T.untyped])) }
    attr_reader :fields

    sig { returns(T.nilable(T::Hash[String, String])) }
    attr_reader :gate_proofs

    sig { returns(T.nilable(FlowSubmitRequestChallengeResponse)) }
    attr_reader :challenge_response

    sig { returns(T.nilable(String)) }
    attr_reader :sso_provider_id

    sig { returns(T.nilable(String)) }
    attr_reader :return_target
  end
end
