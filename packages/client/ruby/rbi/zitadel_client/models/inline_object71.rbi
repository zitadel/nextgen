# typed: true

module ZitadelClient::Models
  module InlineObject71
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(RelNoDefault)) }
    def self.as_rel_no_default(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.rel_no_default_variant?(arg0); end

    sig { params(arg0: RelNoDefault).returns(RelNoDefault) }
    def self.from_rel_no_default(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(RelRevoked)) }
    def self.as_rel_revoked(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.rel_revoked_variant?(arg0); end

    sig { params(arg0: RelRevoked).returns(RelRevoked) }
    def self.from_rel_revoked(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
