# typed: true

module ZitadelClient::Models
  module InlineObject120
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AppFieldImmutable)) }
    def self.as_app_field_immutable(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.app_field_immutable_variant?(arg0); end

    sig { params(arg0: AppFieldImmutable).returns(AppFieldImmutable) }
    def self.from_app_field_immutable(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AppInvalid)) }
    def self.as_app_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.app_invalid_variant?(arg0); end

    sig { params(arg0: AppInvalid).returns(AppInvalid) }
    def self.from_app_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(EvtInvalid)) }
    def self.as_evt_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.evt_invalid_variant?(arg0); end

    sig { params(arg0: EvtInvalid).returns(EvtInvalid) }
    def self.from_evt_invalid(arg0); end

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
