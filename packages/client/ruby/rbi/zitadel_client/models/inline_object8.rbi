# typed: true

module ZitadelClient::Models
  module InlineObject8
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthProjectMismatch)) }
    def self.as_auth_project_mismatch(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_project_mismatch_variant?(arg0); end

    sig { params(arg0: AuthProjectMismatch).returns(AuthProjectMismatch) }
    def self.from_auth_project_mismatch(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthSignInRequired)) }
    def self.as_auth_sign_in_required(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_sign_in_required_variant?(arg0); end

    sig { params(arg0: AuthSignInRequired).returns(AuthSignInRequired) }
    def self.from_auth_sign_in_required(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserPermissionDenied)) }
    def self.as_user_permission_denied(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_permission_denied_variant?(arg0); end

    sig { params(arg0: UserPermissionDenied).returns(UserPermissionDenied) }
    def self.from_user_permission_denied(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserRootProtected)) }
    def self.as_user_root_protected(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_root_protected_variant?(arg0); end

    sig { params(arg0: UserRootProtected).returns(UserRootProtected) }
    def self.from_user_root_protected(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
