# typed: true

module ZitadelClient::Models
  class SecretVariable < Dry::Struct
    class SecretEnum
      TRUE_ = T.let(T.unsafe(nil), T::Boolean)
      VALUES = T.let(T.unsafe(nil), T::Array[T::Boolean])

      sig { returns(T::Array[T::Boolean]) }
      def self.all_vars; end

      sig { params(arg0: T.nilable(T::Boolean)).returns(T.nilable(T::Boolean)) }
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

    sig { params(kwargs: T.untyped).returns(SecretVariable) }
    def with(**kwargs); end

    sig { returns(T::Boolean) }
    attr_reader :secret
  end
end
