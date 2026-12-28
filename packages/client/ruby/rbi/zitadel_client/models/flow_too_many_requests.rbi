# typed: true

module ZitadelClient::Models
  module FlowTooManyRequests
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserPasswordHashingBusy)) }
    def self.as_user_password_hashing_busy(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_password_hashing_busy_variant?(arg0); end

    sig { params(arg0: UserPasswordHashingBusy).returns(UserPasswordHashingBusy) }
    def self.from_user_password_hashing_busy(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowRateLimited)) }
    def self.as_flow_rate_limited(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flow_rate_limited_variant?(arg0); end

    sig { params(arg0: FlowRateLimited).returns(FlowRateLimited) }
    def self.from_flow_rate_limited(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
