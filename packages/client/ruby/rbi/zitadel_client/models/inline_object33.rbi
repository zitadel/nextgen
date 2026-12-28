# typed: true

module ZitadelClient::Models
  module InlineObject33
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(Internal)) }
    def self.as_internal(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.internal_variant?(arg0); end

    sig { params(arg0: Internal).returns(Internal) }
    def self.from_internal(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(TknInvalidTknid)) }
    def self.as_tkn_invalid_tknid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.tkn_invalid_tknid_variant?(arg0); end

    sig { params(arg0: TknInvalidTknid).returns(TknInvalidTknid) }
    def self.from_tkn_invalid_tknid(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
