# typed: true

module ZitadelClient::Models
  module InlineObject32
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

    sig { params(arg0: T.untyped).returns(T.nilable(AuthScopeInsufficient)) }
    def self.as_auth_scope_insufficient(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_scope_insufficient_variant?(arg0); end

    sig { params(arg0: AuthScopeInsufficient).returns(AuthScopeInsufficient) }
    def self.from_auth_scope_insufficient(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(TknPatOwnerNotPlatform)) }
    def self.as_tkn_pat_owner_not_platform(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.tkn_pat_owner_not_platform_variant?(arg0); end

    sig { params(arg0: TknPatOwnerNotPlatform).returns(TknPatOwnerNotPlatform) }
    def self.from_tkn_pat_owner_not_platform(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(TknPatSignInRequired)) }
    def self.as_tkn_pat_sign_in_required(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.tkn_pat_sign_in_required_variant?(arg0); end

    sig { params(arg0: TknPatSignInRequired).returns(TknPatSignInRequired) }
    def self.from_tkn_pat_sign_in_required(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SessProjectMismatch)) }
    def self.as_sess_project_mismatch(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sess_project_mismatch_variant?(arg0); end

    sig { params(arg0: SessProjectMismatch).returns(SessProjectMismatch) }
    def self.from_sess_project_mismatch(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
