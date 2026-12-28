# typed: true

module ZitadelClient::Models
  module InlineObject38
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthCsrfInvalid)) }
    def self.as_auth_csrf_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_csrf_invalid_variant?(arg0); end

    sig { params(arg0: AuthCsrfInvalid).returns(AuthCsrfInvalid) }
    def self.from_auth_csrf_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PlatformPermissionDenied)) }
    def self.as_platform_permission_denied(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.platform_permission_denied_variant?(arg0); end

    sig { params(arg0: PlatformPermissionDenied).returns(PlatformPermissionDenied) }
    def self.from_platform_permission_denied(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthSignInRequired)) }
    def self.as_auth_sign_in_required(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_sign_in_required_variant?(arg0); end

    sig { params(arg0: AuthSignInRequired).returns(AuthSignInRequired) }
    def self.from_auth_sign_in_required(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
