# typed: true

module ZitadelClient::Models
  module InlineObject55
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowCookieExpired)) }
    def self.as_flow_cookie_expired(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flow_cookie_expired_variant?(arg0); end

    sig { params(arg0: FlowCookieExpired).returns(FlowCookieExpired) }
    def self.from_flow_cookie_expired(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowCookieInvalid)) }
    def self.as_flow_cookie_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flow_cookie_invalid_variant?(arg0); end

    sig { params(arg0: FlowCookieInvalid).returns(FlowCookieInvalid) }
    def self.from_flow_cookie_invalid(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
