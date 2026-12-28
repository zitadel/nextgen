# typed: true

module ZitadelClient::Models
  module InlineObject133
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ConnNotFound)) }
    def self.as_conn_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.conn_not_found_variant?(arg0); end

    sig { params(arg0: ConnNotFound).returns(ConnNotFound) }
    def self.from_conn_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SchNotFound)) }
    def self.as_sch_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sch_not_found_variant?(arg0); end

    sig { params(arg0: SchNotFound).returns(SchNotFound) }
    def self.from_sch_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(RelNotFound)) }
    def self.as_rel_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.rel_not_found_variant?(arg0); end

    sig { params(arg0: RelNotFound).returns(RelNotFound) }
    def self.from_rel_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(RelProjectNotFound)) }
    def self.as_rel_project_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.rel_project_not_found_variant?(arg0); end

    sig { params(arg0: RelProjectNotFound).returns(RelProjectNotFound) }
    def self.from_rel_project_not_found(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
