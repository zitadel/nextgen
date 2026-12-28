# typed: true

module ZitadelClient::Models
  module ChallengeResponsePayload
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PasskeyChallengePayload)) }
    def self.as_passkey_challenge_payload(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.passkey_challenge_payload_variant?(arg0); end

    sig { params(arg0: PasskeyChallengePayload).returns(PasskeyChallengePayload) }
    def self.from_passkey_challenge_payload(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
