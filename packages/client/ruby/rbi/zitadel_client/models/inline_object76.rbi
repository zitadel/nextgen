# typed: true

module ZitadelClient::Models
  module InlineObject76
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(EvtInvalid)) }
    def self.as_evt_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.evt_invalid_variant?(arg0); end

    sig { params(arg0: EvtInvalid).returns(EvtInvalid) }
    def self.from_evt_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SchInvalidRequest)) }
    def self.as_sch_invalid_request(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sch_invalid_request_variant?(arg0); end

    sig { params(arg0: SchInvalidRequest).returns(SchInvalidRequest) }
    def self.from_sch_invalid_request(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(OriginInvalid)) }
    def self.as_origin_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.origin_invalid_variant?(arg0); end

    sig { params(arg0: OriginInvalid).returns(OriginInvalid) }
    def self.from_origin_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(OriginPrimaryNotExact)) }
    def self.as_origin_primary_not_exact(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.origin_primary_not_exact_variant?(arg0); end

    sig { params(arg0: OriginPrimaryNotExact).returns(OriginPrimaryNotExact) }
    def self.from_origin_primary_not_exact(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ProjNameInvalid)) }
    def self.as_proj_name_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.proj_name_invalid_variant?(arg0); end

    sig { params(arg0: ProjNameInvalid).returns(ProjNameInvalid) }
    def self.from_proj_name_invalid(arg0); end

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
