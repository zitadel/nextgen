# typed: true

module ZitadelClient::Models
  class ReleaseMetadata < Dry::Struct
    class CreatedByTypeEnum
      HUMAN = T.let(T.unsafe(nil), String)
      SERVICE = T.let(T.unsafe(nil), String)
      SYSTEM = T.let(T.unsafe(nil), String)
      AGENT = T.let(T.unsafe(nil), String)
      VALUES = T.let(T.unsafe(nil), T::Array[String])

      sig { returns(T::Array[String]) }
      def self.all_vars; end

      sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
      def self.validate!(arg0); end
    end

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

    sig { params(kwargs: T.untyped).returns(ReleaseMetadata) }
    def with(**kwargs); end

    sig { returns(T.nilable(String)) }
    attr_reader :message

    sig { returns(T.nilable(String)) }
    attr_reader :git_sha

    sig { returns(T::Boolean) }
    attr_reader :git_dirty

    sig { returns(Time) }
    attr_reader :created_at

    sig { returns(T.nilable(String)) }
    attr_reader :created_by

    sig { returns(T.nilable(String)) }
    attr_reader :created_by_type
  end
end
