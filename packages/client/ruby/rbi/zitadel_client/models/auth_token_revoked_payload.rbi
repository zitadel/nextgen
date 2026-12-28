# typed: true

module ZitadelClient::Models
  class AuthTokenRevokedPayload < Dry::Struct
    class ReasonEnum
      PASSWORD_SET = T.let(T.unsafe(nil), String)
      PASSKEY_REMOVED = T.let(T.unsafe(nil), String)
      APPS_DISCONNECTED = T.let(T.unsafe(nil), String)
      APP_DISCONNECTED = T.let(T.unsafe(nil), String)
      ADMIN_REVOKED = T.let(T.unsafe(nil), String)
      CLIENT_REVOKED = T.let(T.unsafe(nil), String)
      USER_DELETED = T.let(T.unsafe(nil), String)
      IDENTITY_UNLINKED = T.let(T.unsafe(nil), String)
      SCOPES_DECLINED = T.let(T.unsafe(nil), String)
      CLIENT_NOT_ADMITTED = T.let(T.unsafe(nil), String)
      VALUES = T.let(T.unsafe(nil), T::Array[String])

      sig { returns(T::Array[String]) }
      def self.all_vars; end

      sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
      def self.validate!(arg0); end
    end

    class TypeEnum
      PERSONAL_ACCESS_TOKEN = T.let(T.unsafe(nil), String)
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

    sig { params(kwargs: T.untyped).returns(AuthTokenRevokedPayload) }
    def with(**kwargs); end

    sig { returns(T.nilable(String)) }
    attr_reader :reason

    sig { returns(T.nilable(String)) }
    attr_reader :type

    sig { returns(T.nilable(Integer)) }
    attr_reader :count
  end
end
