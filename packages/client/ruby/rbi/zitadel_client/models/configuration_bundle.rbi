# typed: true

module ZitadelClient::Models
  class ConfigurationBundle < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(ConfigurationBundle) }
    def with(**kwargs); end

    sig { returns(T.nilable(T::Array[PublishSchemaRequest])) }
    attr_reader :schemas

    sig { returns(T.nilable(T::Array[FlowDefinition])) }
    attr_reader :flow_definitions

    sig { returns(T.nilable(T::Array[Connection])) }
    attr_reader :connections

    sig { returns(T.nilable(T::Array[Application])) }
    attr_reader :applications

    sig { returns(T.nilable(T::Array[PublishPolicyRequest])) }
    attr_reader :policies

    sig { returns(T.nilable(Branding)) }
    attr_reader :branding

    sig { returns(T.nilable(OauthSettings)) }
    attr_reader :oauth
  end
end
