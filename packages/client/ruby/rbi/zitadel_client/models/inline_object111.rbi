# typed: true

module ZitadelClient::Models
  module InlineObject111
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthUnauthorized)) }
    def self.as_auth_unauthorized(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_unauthorized_variant?(arg0); end

    sig { params(arg0: AuthUnauthorized).returns(AuthUnauthorized) }
    def self.from_auth_unauthorized(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SessTokenInvalid)) }
    def self.as_sess_token_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sess_token_invalid_variant?(arg0); end

    sig { params(arg0: SessTokenInvalid).returns(SessTokenInvalid) }
    def self.from_sess_token_invalid(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
