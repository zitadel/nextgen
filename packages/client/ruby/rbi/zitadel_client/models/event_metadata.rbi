# typed: true

module ZitadelClient::Models
  class EventMetadata < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(EventMetadata) }
    def with(**kwargs); end

    ADDITIONAL_PROPERTIES = T.let(T.unsafe(nil), T::Boolean)

    sig { returns(T.nilable(T::Hash[String, T.untyped])) }
    attr_reader :additional_properties

    sig { returns(T.nilable(EventMetadataAuthorization)) }
    attr_reader :authorization

    sig { returns(T.nilable(String)) }
    attr_reader :target_project_id

    sig { returns(T.nilable(String)) }
    attr_reader :trace_id

    sig { returns(T.nilable(String)) }
    attr_reader :invoked_by

    sig { returns(T.nilable(EventMetadataMcp)) }
    attr_reader :mcp

    sig { returns(T.nilable(EventMetadataClient)) }
    attr_reader :client

    sig { returns(T.nilable(EventMetadataVisitor)) }
    attr_reader :visitor
  end
end
