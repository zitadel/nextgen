# typed: true

module ZitadelClient::Models
  module InlineObject134
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AppRegistered)) }
    def self.as_app_registered(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.app_registered_variant?(arg0); end

    sig { params(arg0: AppRegistered).returns(AppRegistered) }
    def self.from_app_registered(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AppRevisionConflict)) }
    def self.as_app_revision_conflict(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.app_revision_conflict_variant?(arg0); end

    sig { params(arg0: AppRevisionConflict).returns(AppRevisionConflict) }
    def self.from_app_revision_conflict(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ConnIssuerTaken)) }
    def self.as_conn_issuer_taken(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.conn_issuer_taken_variant?(arg0); end

    sig { params(arg0: ConnIssuerTaken).returns(ConnIssuerTaken) }
    def self.from_conn_issuer_taken(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SchAlreadyExists)) }
    def self.as_sch_already_exists(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sch_already_exists_variant?(arg0); end

    sig { params(arg0: SchAlreadyExists).returns(SchAlreadyExists) }
    def self.from_sch_already_exists(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PolRevisionConflict)) }
    def self.as_pol_revision_conflict(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.pol_revision_conflict_variant?(arg0); end

    sig { params(arg0: PolRevisionConflict).returns(PolRevisionConflict) }
    def self.from_pol_revision_conflict(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
