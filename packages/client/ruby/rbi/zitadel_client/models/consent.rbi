# typed: true

module ZitadelClient::Models
  class Consent < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(Consent) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :id

    sig { returns(String) }
    attr_reader :client_id

    sig { returns(T.nilable(String)) }
    attr_reader :client_name

    sig { returns(T.nilable(String)) }
    attr_reader :resource

    sig { returns(T::Array[String]) }
    attr_reader :scopes

    sig { returns(T::Array[String]) }
    attr_reader :declined_scopes

    sig { returns(Time) }
    attr_reader :created_at

    sig { returns(Time) }
    attr_reader :updated_at

    sig { returns(Time) }
    attr_reader :expires_at
  end
end
