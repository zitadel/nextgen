# typed: true

module ZitadelClient::Models
  module InlineObject40
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PlatformAdminFromConfiguration)) }
    def self.as_platform_admin_from_configuration(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.platform_admin_from_configuration_variant?(arg0); end

    sig { params(arg0: PlatformAdminFromConfiguration).returns(PlatformAdminFromConfiguration) }
    def self.from_platform_admin_from_configuration(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PlatformAdminUserNotActive)) }
    def self.as_platform_admin_user_not_active(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.platform_admin_user_not_active_variant?(arg0); end

    sig { params(arg0: PlatformAdminUserNotActive).returns(PlatformAdminUserNotActive) }
    def self.from_platform_admin_user_not_active(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
