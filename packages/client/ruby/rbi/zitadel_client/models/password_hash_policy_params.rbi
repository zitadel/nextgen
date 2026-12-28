# typed: true

module ZitadelClient::Models
  class PasswordHashPolicyParams < Dry::Struct
    class HashEnum
      SHA1 = T.let(T.unsafe(nil), String)
      SHA224 = T.let(T.unsafe(nil), String)
      SHA256 = T.let(T.unsafe(nil), String)
      SHA384 = T.let(T.unsafe(nil), String)
      SHA512 = T.let(T.unsafe(nil), String)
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

    sig { params(kwargs: T.untyped).returns(PasswordHashPolicyParams) }
    def with(**kwargs); end

    sig { returns(T.nilable(Integer)) }
    attr_reader :time

    sig { returns(T.nilable(Integer)) }
    attr_reader :memory

    sig { returns(T.nilable(Integer)) }
    attr_reader :threads

    sig { returns(T.nilable(Integer)) }
    attr_reader :cost

    sig { returns(T.nilable(Integer)) }
    attr_reader :rounds

    sig { returns(T.nilable(String)) }
    attr_reader :_hash
  end
end
