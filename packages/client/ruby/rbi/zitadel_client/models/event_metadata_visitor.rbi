# typed: true

module ZitadelClient::Models
  class EventMetadataVisitor < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(EventMetadataVisitor) }
    def with(**kwargs); end

    sig { returns(T.nilable(String)) }
    attr_reader :ip

    sig { returns(T.nilable(String)) }
    attr_reader :user_agent

    sig { returns(T.nilable(String)) }
    attr_reader :origin
  end
end
