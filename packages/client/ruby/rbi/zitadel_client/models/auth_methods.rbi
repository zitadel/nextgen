# typed: true

module ZitadelClient::Models
  class AuthMethods < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(AuthMethods) }
    def with(**kwargs); end

    sig { returns(T.nilable(AuthMethod)) }
    attr_reader :password

    sig { returns(T.nilable(AuthMethod)) }
    attr_reader :passkey

    sig { returns(T.nilable(AuthMethod)) }
    attr_reader :magic_link

    sig { returns(T.nilable(SsoAuthMethod)) }
    attr_reader :sso

    sig { returns(T.nilable(AuthMethod)) }
    attr_reader :otp
  end
end
