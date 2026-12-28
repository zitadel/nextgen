# typed: true

module ZitadelClient::Models
  class ConnectionOidc < Dry::Struct
    class TokenEndpointAuthMethodEnum
      CLIENT_SECRET_BASIC = T.let(T.unsafe(nil), String)
      CLIENT_SECRET_POST = T.let(T.unsafe(nil), String)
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

    sig { params(kwargs: T.untyped).returns(ConnectionOidc) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :issuer

    sig { returns(T.nilable(String)) }
    attr_reader :jwks_uri

    sig { returns(T.nilable(T::Boolean)) }
    attr_reader :id_token_mapping

    sig { returns(T.nilable(String)) }
    attr_reader :authorization_endpoint

    sig { returns(T.nilable(String)) }
    attr_reader :token_endpoint

    sig { returns(T.nilable(String)) }
    attr_reader :userinfo_endpoint

    sig { returns(String) }
    attr_reader :client_id

    sig { returns(String) }
    attr_reader :client_secret

    sig { returns(T.nilable(String)) }
    attr_reader :token_endpoint_auth_method

    sig { returns(T::Set[String]) }
    attr_reader :scopes

    sig { returns(T.nilable(T::Boolean)) }
    attr_reader :pkce_enabled

    sig { returns(T.nilable(T::Hash[String, String])) }
    attr_reader :static_authorize_parameters
  end
end
