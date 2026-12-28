# typed: true

module ZitadelClient::Models
  class DeploymentMetadata < Dry::Struct
    class DeployedByTypeEnum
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

    sig { params(kwargs: T.untyped).returns(DeploymentMetadata) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :reason

    sig { returns(T.nilable(String)) }
    attr_reader :message

    sig { returns(T.nilable(String)) }
    attr_reader :rollback_to

    sig { returns(T.nilable(String)) }
    attr_reader :deployed_by

    sig { returns(T.nilable(String)) }
    attr_reader :deployed_by_type
  end
end
