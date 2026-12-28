# typed: true

module ZitadelClient::Models
  class User < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(User) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :id

    sig { returns(String) }
    attr_reader :schema

    sig { returns(T::Hash[String, T.untyped]) }
    attr_reader :_attributes

    sig { returns(UserMetadata) }
    attr_reader :metadata

    sig { returns(T.nilable(String)) }
    attr_reader :identifier

    sig { returns(T.nilable(String)) }
    attr_reader :identifier_property

    sig { returns(T.nilable(String)) }
    attr_reader :display

    sig { returns(T.nilable(T::Array[UserTeam])) }
    attr_reader :teams

    sig { returns(T.nilable(T::Boolean)) }
    attr_reader :teams_truncated
  end
end
