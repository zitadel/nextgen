# typed: true

module ZitadelClient::Models
  class BuildReleaseRequest < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(BuildReleaseRequest) }
    def with(**kwargs); end

    sig { returns(ConfigurationBundle) }
    attr_reader :bundle

    sig { returns(T.nilable(String)) }
    attr_reader :message

    sig { returns(T.nilable(String)) }
    attr_reader :git_sha

    sig { returns(T.nilable(T::Boolean)) }
    attr_reader :git_dirty
  end
end
