# typed: true

module ZitadelClient::Models
  class AuthRequestExchangeFailedPayload < Dry::Struct
    class ReasonEnum
      CLIENT_MISMATCH = T.let(T.unsafe(nil), String)
      CODE_EXPIRED = T.let(T.unsafe(nil), String)
      REDIRECT_URI_MISMATCH = T.let(T.unsafe(nil), String)
      CODE_VERIFIER_MISSING = T.let(T.unsafe(nil), String)
      CODE_VERIFIER_INVALID = T.let(T.unsafe(nil), String)
      CODE_VERIFIER_UNEXPECTED = T.let(T.unsafe(nil), String)
      RESOURCE_MISMATCH = T.let(T.unsafe(nil), String)
      RELEASE_REVOKED = T.let(T.unsafe(nil), String)
      SESSION_NOT_ACTIVE = T.let(T.unsafe(nil), String)
      USER_NOT_ACTIVE = T.let(T.unsafe(nil), String)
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

    sig { params(kwargs: T.untyped).returns(AuthRequestExchangeFailedPayload) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :client_id

    sig { returns(String) }
    attr_reader :reason
  end
end
