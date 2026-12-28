# typed: true

module ZitadelClient::Models
  module InlineObject160
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(VarDecryptionFailed)) }
    def self.as_var_decryption_failed(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.var_decryption_failed_variant?(arg0); end

    sig { params(arg0: VarDecryptionFailed).returns(VarDecryptionFailed) }
    def self.from_var_decryption_failed(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(Internal)) }
    def self.as_internal(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.internal_variant?(arg0); end

    sig { params(arg0: Internal).returns(Internal) }
    def self.from_internal(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
