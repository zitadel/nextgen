# typed: true

module ZitadelClient::Models
  module GetProjectClaimStatus410Response
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ProjClaimExpired)) }
    def self.as_proj_claim_expired(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.proj_claim_expired_variant?(arg0); end

    sig { params(arg0: ProjClaimExpired).returns(ProjClaimExpired) }
    def self.from_proj_claim_expired(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ProjClaimWindowExpired)) }
    def self.as_proj_claim_window_expired(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.proj_claim_window_expired_variant?(arg0); end

    sig { params(arg0: ProjClaimWindowExpired).returns(ProjClaimWindowExpired) }
    def self.from_proj_claim_window_expired(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
