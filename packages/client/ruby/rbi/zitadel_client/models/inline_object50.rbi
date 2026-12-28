# typed: true

module ZitadelClient::Models
  module InlineObject50
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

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

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
