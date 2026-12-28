# typed: true

module ZitadelClient::Models
  module InlineObject65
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

    sig { params(arg0: T.untyped).returns(T.nilable(ProjMismatch)) }
    def self.as_proj_mismatch(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.proj_mismatch_variant?(arg0); end

    sig { params(arg0: ProjMismatch).returns(ProjMismatch) }
    def self.from_proj_mismatch(arg0); end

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

    sig { params(arg0: T.untyped).returns(T.nilable(SignInMethodNotAllowed)) }
    def self.as_sign_in_method_not_allowed(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sign_in_method_not_allowed_variant?(arg0); end

    sig { params(arg0: SignInMethodNotAllowed).returns(SignInMethodNotAllowed) }
    def self.from_sign_in_method_not_allowed(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SignInRefused)) }
    def self.as_sign_in_refused(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sign_in_refused_variant?(arg0); end

    sig { params(arg0: SignInRefused).returns(SignInRefused) }
    def self.from_sign_in_refused(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SignUpCaptchaRefused)) }
    def self.as_sign_up_captcha_refused(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sign_up_captcha_refused_variant?(arg0); end

    sig { params(arg0: SignUpCaptchaRefused).returns(SignUpCaptchaRefused) }
    def self.from_sign_up_captcha_refused(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SignUpClosed)) }
    def self.as_sign_up_closed(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sign_up_closed_variant?(arg0); end

    sig { params(arg0: SignUpClosed).returns(SignUpClosed) }
    def self.from_sign_up_closed(arg0); end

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
