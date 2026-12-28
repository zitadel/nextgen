# typed: true

module ZitadelClient::Models
  class Field < Dry::Struct
    class TypeEnum
      TEXT = T.let(T.unsafe(nil), String)
      EMAIL = T.let(T.unsafe(nil), String)
      PASSWORD = T.let(T.unsafe(nil), String)
      TEL = T.let(T.unsafe(nil), String)
      NUMBER = T.let(T.unsafe(nil), String)
      URL = T.let(T.unsafe(nil), String)
      DATE = T.let(T.unsafe(nil), String)
      DATE_TIME = T.let(T.unsafe(nil), String)
      HIDDEN = T.let(T.unsafe(nil), String)
      CHECKBOX = T.let(T.unsafe(nil), String)
      SELECT = T.let(T.unsafe(nil), String)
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

    sig { params(kwargs: T.untyped).returns(Field) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :name

    sig { returns(String) }
    attr_reader :type

    sig { returns(String) }
    attr_reader :text_key

    sig { returns(T.nilable(String)) }
    attr_reader :autocomplete

    sig { returns(T.nilable(T::Boolean)) }
    attr_reader :required

    sig { returns(T.untyped) }
    attr_reader :value

    sig { returns(T.nilable(T::Boolean)) }
    attr_reader :read_only

    sig { returns(T.nilable(FieldValidation)) }
    attr_reader :validation
  end
end
