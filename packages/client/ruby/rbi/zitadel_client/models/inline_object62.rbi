# typed: true

module ZitadelClient::Models
  module InlineObject62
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

    sig { params(arg0: T.untyped).returns(T.nilable(ProjNotFound)) }
    def self.as_proj_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.proj_not_found_variant?(arg0); end

    sig { params(arg0: ProjNotFound).returns(ProjNotFound) }
    def self.from_proj_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(RelNotFound)) }
    def self.as_rel_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.rel_not_found_variant?(arg0); end

    sig { params(arg0: RelNotFound).returns(RelNotFound) }
    def self.from_rel_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SessNotFound)) }
    def self.as_sess_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sess_not_found_variant?(arg0); end

    sig { params(arg0: SessNotFound).returns(SessNotFound) }
    def self.from_sess_not_found(arg0); end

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
