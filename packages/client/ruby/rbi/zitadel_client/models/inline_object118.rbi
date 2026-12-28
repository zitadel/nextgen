# typed: true

module ZitadelClient::Models
  module InlineObject118
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ConnRevisionConflict)) }
    def self.as_conn_revision_conflict(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.conn_revision_conflict_variant?(arg0); end

    sig { params(arg0: ConnRevisionConflict).returns(ConnRevisionConflict) }
    def self.from_conn_revision_conflict(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ConnIssuerTaken)) }
    def self.as_conn_issuer_taken(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.conn_issuer_taken_variant?(arg0); end

    sig { params(arg0: ConnIssuerTaken).returns(ConnIssuerTaken) }
    def self.from_conn_issuer_taken(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
