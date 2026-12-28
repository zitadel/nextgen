# typed: true

module ZitadelClient::Models
  module VerifyChallengeRequest
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(IdentifierProof)) }
    def self.as_identifier_proof(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.identifier_proof_variant?(arg0); end

    sig { params(arg0: IdentifierProof).returns(IdentifierProof) }
    def self.from_identifier_proof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PasswordProof)) }
    def self.as_password_proof(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.password_proof_variant?(arg0); end

    sig { params(arg0: PasswordProof).returns(PasswordProof) }
    def self.from_password_proof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PasskeyProof)) }
    def self.as_passkey_proof(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.passkey_proof_variant?(arg0); end

    sig { params(arg0: PasskeyProof).returns(PasskeyProof) }
    def self.from_passkey_proof(arg0); end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
