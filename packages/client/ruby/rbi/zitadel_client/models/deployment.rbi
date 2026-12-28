# typed: true

module ZitadelClient::Models
  class Deployment < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(Deployment) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :id

    sig { returns(String) }
    attr_reader :project_id

    sig { returns(String) }
    attr_reader :release_id

    sig { returns(String) }
    attr_reader :kind

    sig { returns(T::Array[DeploymentTarget]) }
    attr_reader :targets

    sig { returns(String) }
    attr_reader :status

    sig { returns(Time) }
    attr_reader :deployed_at

    sig { returns(DeploymentMetadata) }
    attr_reader :metadata

    sig { returns(T.nilable(Release)) }
    attr_reader :release
  end
end
