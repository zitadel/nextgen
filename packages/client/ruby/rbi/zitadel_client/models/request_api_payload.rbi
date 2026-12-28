# typed: true

module ZitadelClient::Models
  class RequestApiPayload < Dry::Struct
    class MethodEnum
      GET = T.let(T.unsafe(nil), String)
      POST = T.let(T.unsafe(nil), String)
      PUT = T.let(T.unsafe(nil), String)
      PATCH = T.let(T.unsafe(nil), String)
      DELETE = T.let(T.unsafe(nil), String)
      HEAD = T.let(T.unsafe(nil), String)
      OPTIONS = T.let(T.unsafe(nil), String)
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

    sig { params(kwargs: T.untyped).returns(RequestApiPayload) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :operation_id

    sig { returns(String) }
    attr_reader :_method

    sig { returns(String) }
    attr_reader :route_template

    sig { returns(Integer) }
    attr_reader :status

    sig { returns(Integer) }
    attr_reader :duration_ms
  end
end
