# typed: true

module ZitadelClient::Models
  module InlineObject131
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

    sig { params(arg0: T.untyped).returns(T.nilable(RelInvalid)) }
    def self.as_rel_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.rel_invalid_variant?(arg0); end

    sig { params(arg0: RelInvalid).returns(RelInvalid) }
    def self.from_rel_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(RelRevisionNotFound)) }
    def self.as_rel_revision_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.rel_revision_not_found_variant?(arg0); end

    sig { params(arg0: RelRevisionNotFound).returns(RelRevisionNotFound) }
    def self.from_rel_revision_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(RelRevisionUnpinnable)) }
    def self.as_rel_revision_unpinnable(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.rel_revision_unpinnable_variant?(arg0); end

    sig { params(arg0: RelRevisionUnpinnable).returns(RelRevisionUnpinnable) }
    def self.from_rel_revision_unpinnable(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(RelUnresolvedReference)) }
    def self.as_rel_unresolved_reference(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.rel_unresolved_reference_variant?(arg0); end

    sig { params(arg0: RelUnresolvedReference).returns(RelUnresolvedReference) }
    def self.from_rel_unresolved_reference(arg0); end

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
