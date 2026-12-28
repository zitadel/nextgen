# typed: true

module ZitadelClient::Models
  class CreateApplicationResponse < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(CreateApplicationResponse) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :id

    sig { returns(String) }
    attr_reader :revision_id

    sig { returns(String) }
    attr_reader :slug

    sig { returns(T::Boolean) }
    attr_reader :declared

    sig { returns(Time) }
    attr_reader :created_at

    sig { returns(Time) }
    attr_reader :updated_at

    sig { returns(Application) }
    attr_reader :definition

    sig { returns(T.nilable(T::Array[ApplicationClientSecret])) }
    attr_reader :client_secrets
  end
end
