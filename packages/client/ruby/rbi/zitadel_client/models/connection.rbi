# typed: true

module ZitadelClient::Models
  class Connection < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(Connection) }
    def with(**kwargs); end

    sig { returns(T.nilable(String)) }
    attr_reader :schema

    sig { returns(String) }
    attr_reader :slug

    sig { returns(T.nilable(String)) }
    attr_reader :protocol

    sig { returns(T.nilable(String)) }
    attr_reader :template

    sig { returns(String) }
    attr_reader :display_name

    sig { returns(T.nilable(String)) }
    attr_reader :subject_claim

    sig { returns(T.nilable(T::Hash[String, String])) }
    attr_reader :claim_mapping

    sig { returns(T.nilable(T::Hash[String, ConnectionVerifiedClaimsValue])) }
    attr_reader :verified_claims

    sig { returns(T.nilable(ConnectionProvisioning)) }
    attr_reader :provisioning

    sig { returns(T.nilable(ConnectionOidc)) }
    attr_reader :oidc

    sig { returns(T.nilable(ConnectionIdJag)) }
    attr_reader :id_jag
  end
end
