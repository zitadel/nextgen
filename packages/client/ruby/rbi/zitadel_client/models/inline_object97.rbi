# typed: true

module ZitadelClient::Models
  module InlineObject97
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

    sig { params(arg0: T.untyped).returns(T.nilable(SchFetchDenied)) }
    def self.as_sch_fetch_denied(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sch_fetch_denied_variant?(arg0); end

    sig { params(arg0: SchFetchDenied).returns(SchFetchDenied) }
    def self.from_sch_fetch_denied(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SchFetchDowngrade)) }
    def self.as_sch_fetch_downgrade(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sch_fetch_downgrade_variant?(arg0); end

    sig { params(arg0: SchFetchDowngrade).returns(SchFetchDowngrade) }
    def self.from_sch_fetch_downgrade(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SchFetchTimeout)) }
    def self.as_sch_fetch_timeout(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sch_fetch_timeout_variant?(arg0); end

    sig { params(arg0: SchFetchTimeout).returns(SchFetchTimeout) }
    def self.from_sch_fetch_timeout(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SchFetchTooLarge)) }
    def self.as_sch_fetch_too_large(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sch_fetch_too_large_variant?(arg0); end

    sig { params(arg0: SchFetchTooLarge).returns(SchFetchTooLarge) }
    def self.from_sch_fetch_too_large(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SchFetchTooManyRedirects)) }
    def self.as_sch_fetch_too_many_redirects(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sch_fetch_too_many_redirects_variant?(arg0); end

    sig { params(arg0: SchFetchTooManyRedirects).returns(SchFetchTooManyRedirects) }
    def self.from_sch_fetch_too_many_redirects(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SchInvalidRequest)) }
    def self.as_sch_invalid_request(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sch_invalid_request_variant?(arg0); end

    sig { params(arg0: SchInvalidRequest).returns(SchInvalidRequest) }
    def self.from_sch_invalid_request(arg0); end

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
