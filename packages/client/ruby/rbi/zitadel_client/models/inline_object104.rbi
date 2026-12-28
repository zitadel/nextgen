# typed: true

module ZitadelClient::Models
  module InlineObject104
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

    sig { params(arg0: T.untyped).returns(T.nilable(FlowdefSchemaFetchFailed)) }
    def self.as_flowdef_schema_fetch_failed(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flowdef_schema_fetch_failed_variant?(arg0); end

    sig { params(arg0: FlowdefSchemaFetchFailed).returns(FlowdefSchemaFetchFailed) }
    def self.from_flowdef_schema_fetch_failed(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
