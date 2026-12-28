# typed: true

module ZitadelClient::Models
  class CreateDeploymentRequest < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(CreateDeploymentRequest) }
    def with(**kwargs); end

    sig { returns(T.nilable(String)) }
    attr_reader :release_id

    sig { returns(T.nilable(String)) }
    attr_reader :content_hash

    sig { returns(DeploymentTargetsRequest) }
    attr_reader :targets

    sig { returns(T.nilable(ISO8601::Duration)) }
    attr_reader :ttl

    sig { returns(T.nilable(String)) }
    attr_reader :reason

    sig { returns(T.nilable(String)) }
    attr_reader :message

    sig { returns(T.nilable(String)) }
    attr_reader :expected_deployment_id
  end
end
