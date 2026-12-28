# typed: true

module ZitadelClient::Models
  class UserUpdatedPayload < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(UserUpdatedPayload) }
    def with(**kwargs); end

    sig { returns(T.nilable(String)) }
    attr_reader :schema_id

    sig { returns(T.nilable(T::Array[String])) }
    attr_reader :attribute_keys

    sig { returns(T.nilable(T::Hash[String, T.untyped])) }
    attr_reader :_attributes
  end
end
