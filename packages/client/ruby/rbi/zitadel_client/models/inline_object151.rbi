# typed: true

module ZitadelClient::Models
  module InlineObject151
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(InvAlreadyMember)) }
    def self.as_inv_already_member(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.inv_already_member_variant?(arg0); end

    sig { params(arg0: InvAlreadyMember).returns(InvAlreadyMember) }
    def self.from_inv_already_member(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(InvPlatformRequired)) }
    def self.as_inv_platform_required(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.inv_platform_required_variant?(arg0); end

    sig { params(arg0: InvPlatformRequired).returns(InvPlatformRequired) }
    def self.from_inv_platform_required(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(InvProjectUnclaimed)) }
    def self.as_inv_project_unclaimed(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.inv_project_unclaimed_variant?(arg0); end

    sig { params(arg0: InvProjectUnclaimed).returns(InvProjectUnclaimed) }
    def self.from_inv_project_unclaimed(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
