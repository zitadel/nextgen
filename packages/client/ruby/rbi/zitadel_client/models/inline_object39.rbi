# typed: true

module ZitadelClient::Models
  module InlineObject39
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PlatformAdminNotFound)) }
    def self.as_platform_admin_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.platform_admin_not_found_variant?(arg0); end

    sig { params(arg0: PlatformAdminNotFound).returns(PlatformAdminNotFound) }
    def self.from_platform_admin_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PlatformAdminUserNotFound)) }
    def self.as_platform_admin_user_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.platform_admin_user_not_found_variant?(arg0); end

    sig { params(arg0: PlatformAdminUserNotFound).returns(PlatformAdminUserNotFound) }
    def self.from_platform_admin_user_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ReqNotFound)) }
    def self.as_req_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.req_not_found_variant?(arg0); end

    sig { params(arg0: ReqNotFound).returns(ReqNotFound) }
    def self.from_req_not_found(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
