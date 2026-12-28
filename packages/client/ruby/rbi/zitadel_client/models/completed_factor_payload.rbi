# typed: true

module ZitadelClient::Models
  module CompletedFactorPayload
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(IdentifierFactorPayload)) }
    def self.as_identifier_factor_payload(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.identifier_factor_payload_variant?(arg0); end

    sig { params(arg0: IdentifierFactorPayload).returns(IdentifierFactorPayload) }
    def self.from_identifier_factor_payload(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PasswordFactorPayload)) }
    def self.as_password_factor_payload(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.password_factor_payload_variant?(arg0); end

    sig { params(arg0: PasswordFactorPayload).returns(PasswordFactorPayload) }
    def self.from_password_factor_payload(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PasskeyFactorPayload)) }
    def self.as_passkey_factor_payload(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.passkey_factor_payload_variant?(arg0); end

    sig { params(arg0: PasskeyFactorPayload).returns(PasskeyFactorPayload) }
    def self.from_passkey_factor_payload(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
