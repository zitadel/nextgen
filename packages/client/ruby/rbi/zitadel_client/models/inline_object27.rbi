# typed: true

module ZitadelClient::Models
  module InlineObject27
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

    sig { params(arg0: T.untyped).returns(T.nilable(ProjOriginNotAllowed)) }
    def self.as_proj_origin_not_allowed(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.proj_origin_not_allowed_variant?(arg0); end

    sig { params(arg0: ProjOriginNotAllowed).returns(ProjOriginNotAllowed) }
    def self.from_proj_origin_not_allowed(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ProjPreviewNotLive)) }
    def self.as_proj_preview_not_live(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.proj_preview_not_live_variant?(arg0); end

    sig { params(arg0: ProjPreviewNotLive).returns(ProjPreviewNotLive) }
    def self.from_proj_preview_not_live(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SessProjectMismatch)) }
    def self.as_sess_project_mismatch(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sess_project_mismatch_variant?(arg0); end

    sig { params(arg0: SessProjectMismatch).returns(SessProjectMismatch) }
    def self.from_sess_project_mismatch(arg0); end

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
