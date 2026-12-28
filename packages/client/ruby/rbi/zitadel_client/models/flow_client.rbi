# typed: true

module ZitadelClient::Models
  class FlowClient < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(FlowClient) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :client_id

    sig { returns(T.nilable(String)) }
    attr_reader :application_id

    sig { returns(String) }
    attr_reader :name

    sig { returns(String) }
    attr_reader :redirect_host

    sig { returns(T.nilable(String)) }
    attr_reader :document_host

    sig { returns(T::Boolean) }
    attr_reader :first_party
  end
end
