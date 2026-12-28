# typed: true

module ZitadelClient::Models
  module ClaimStatusResponse
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ClaimStatusPending)) }
    def self.as_claim_status_pending(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.claim_status_pending_variant?(arg0); end

    sig { params(arg0: ClaimStatusPending).returns(ClaimStatusPending) }
    def self.from_claim_status_pending(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ClaimStatusCompleted)) }
    def self.as_claim_status_completed(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.claim_status_completed_variant?(arg0); end

    sig { params(arg0: ClaimStatusCompleted).returns(ClaimStatusCompleted) }
    def self.from_claim_status_completed(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
