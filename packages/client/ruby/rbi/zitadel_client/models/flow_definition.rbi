# typed: true

module ZitadelClient::Models
  class FlowDefinition < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(FlowDefinition) }
    def with(**kwargs); end

    sig { returns(T.nilable(String)) }
    attr_reader :schema

    sig { returns(String) }
    attr_reader :name

    sig { returns(String) }
    attr_reader :user_schema

    sig { returns(T::Hash[String, String]) }
    attr_reader :purposes

    sig { returns(T.nilable(FlowAudience)) }
    attr_reader :audience

    sig { returns(T::Array[FlowDefinitionStep]) }
    attr_reader :steps
  end
end
