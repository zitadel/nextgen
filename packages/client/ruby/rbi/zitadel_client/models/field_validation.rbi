# typed: true

module ZitadelClient::Models
  class FieldValidation < Dry::Struct
    class FormatEnum
      EMAIL = T.let(T.unsafe(nil), String)
      DATE_TIME = T.let(T.unsafe(nil), String)
      UUID = T.let(T.unsafe(nil), String)
      URI = T.let(T.unsafe(nil), String)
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

    sig { params(kwargs: T.untyped).returns(FieldValidation) }
    def with(**kwargs); end

    sig { returns(T.nilable(String)) }
    attr_reader :format

    sig { returns(T.nilable(Integer)) }
    attr_reader :min_length

    sig { returns(T.nilable(Integer)) }
    attr_reader :max_length

    sig { returns(T.nilable(T::Array[String])) }
    attr_reader :enum

    sig { returns(T.untyped) }
    attr_reader :const
  end
end
