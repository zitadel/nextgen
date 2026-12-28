# typed: true

module ZitadelClient::Models
  module InlineObject58
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AttNotFound)) }
    def self.as_att_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.att_not_found_variant?(arg0); end

    sig { params(arg0: AttNotFound).returns(AttNotFound) }
    def self.from_att_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(DepNotFound)) }
    def self.as_dep_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.dep_not_found_variant?(arg0); end

    sig { params(arg0: DepNotFound).returns(DepNotFound) }
    def self.from_dep_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowNotFound)) }
    def self.as_flow_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flow_not_found_variant?(arg0); end

    sig { params(arg0: FlowNotFound).returns(FlowNotFound) }
    def self.from_flow_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(RelNotFound)) }
    def self.as_rel_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.rel_not_found_variant?(arg0); end

    sig { params(arg0: RelNotFound).returns(RelNotFound) }
    def self.from_rel_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserIdentityLinkNotFound)) }
    def self.as_user_identity_link_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_identity_link_not_found_variant?(arg0); end

    sig { params(arg0: UserIdentityLinkNotFound).returns(UserIdentityLinkNotFound) }
    def self.from_user_identity_link_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserNotFound)) }
    def self.as_user_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_not_found_variant?(arg0); end

    sig { params(arg0: UserNotFound).returns(UserNotFound) }
    def self.from_user_not_found(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
