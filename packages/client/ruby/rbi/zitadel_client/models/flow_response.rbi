# typed: true

module ZitadelClient::Models
  class FlowResponse < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(FlowResponse) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :id

    sig { returns(String) }
    attr_reader :session_id

    sig { returns(T.nilable(String)) }
    attr_reader :session_token

    sig { returns(FlowStep) }
    attr_reader :step

    sig { returns(T.nilable(Branding)) }
    attr_reader :branding

    sig { returns(T.nilable(FlowClient)) }
    attr_reader :client

    sig { returns(T.nilable(String)) }
    attr_reader :redirect_uri

    sig { returns(T.nilable(String)) }
    attr_reader :handoff_token

    sig { returns(T.nilable(Time)) }
    attr_reader :handoff_token_expires_at
  end
end
