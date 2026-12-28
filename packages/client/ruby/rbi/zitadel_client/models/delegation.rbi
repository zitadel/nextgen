# typed: true

module ZitadelClient::Models
  class Delegation < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(Delegation) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :id

    sig { returns(String) }
    attr_reader :project_id

    sig { returns(String) }
    attr_reader :type

    sig { returns(String) }
    attr_reader :user_id

    sig { returns(String) }
    attr_reader :client_id

    sig { returns(String) }
    attr_reader :grantor

    sig { returns(String) }
    attr_reader :connection_id

    sig { returns(T.nilable(String)) }
    attr_reader :resource

    sig { returns(T::Array[String]) }
    attr_reader :scopes

    sig { returns(T.nilable(String)) }
    attr_reader :issuer

    sig { returns(Time) }
    attr_reader :created_at

    sig { returns(Time) }
    attr_reader :expires_at

    sig { returns(T.nilable(Time)) }
    attr_reader :revoked_at

    sig { returns(T.nilable(String)) }
    attr_reader :revoked_reason

    sig { returns(T::Boolean) }
    attr_reader :active
  end
end
