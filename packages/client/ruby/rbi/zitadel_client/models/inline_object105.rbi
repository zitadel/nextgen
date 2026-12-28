# typed: true

module ZitadelClient::Models
  module InlineObject105
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowdefMissingId)) }
    def self.as_flowdef_missing_id(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flowdef_missing_id_variant?(arg0); end

    sig { params(arg0: FlowdefMissingId).returns(FlowdefMissingId) }
    def self.from_flowdef_missing_id(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowdefMissingProjectId)) }
    def self.as_flowdef_missing_project_id(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flowdef_missing_project_id_variant?(arg0); end

    sig { params(arg0: FlowdefMissingProjectId).returns(FlowdefMissingProjectId) }
    def self.from_flowdef_missing_project_id(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ReqInvalid)) }
    def self.as_req_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.req_invalid_variant?(arg0); end

    sig { params(arg0: ReqInvalid).returns(ReqInvalid) }
    def self.from_req_invalid(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
