# typed: true

module ZitadelClient::Models
  module InlineObject84
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ClaimChallengeNotFound)) }
    def self.as_claim_challenge_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.claim_challenge_not_found_variant?(arg0); end

    sig { params(arg0: ClaimChallengeNotFound).returns(ClaimChallengeNotFound) }
    def self.from_claim_challenge_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ProjNotFound)) }
    def self.as_proj_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.proj_not_found_variant?(arg0); end

    sig { params(arg0: ProjNotFound).returns(ProjNotFound) }
    def self.from_proj_not_found(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
