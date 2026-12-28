# typed: true

module ZitadelClient::Models
  module InlineObject101
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowdefNotFound)) }
    def self.as_flowdef_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flowdef_not_found_variant?(arg0); end

    sig { params(arg0: FlowdefNotFound).returns(FlowdefNotFound) }
    def self.from_flowdef_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SchNotFound)) }
    def self.as_sch_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sch_not_found_variant?(arg0); end

    sig { params(arg0: SchNotFound).returns(SchNotFound) }
    def self.from_sch_not_found(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
