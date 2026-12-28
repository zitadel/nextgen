# typed: true

module ZitadelClient::Models
  module InlineObject98
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SchAlreadyExists)) }
    def self.as_sch_already_exists(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sch_already_exists_variant?(arg0); end

    sig { params(arg0: SchAlreadyExists).returns(SchAlreadyExists) }
    def self.from_sch_already_exists(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SchRevisionConflict)) }
    def self.as_sch_revision_conflict(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sch_revision_conflict_variant?(arg0); end

    sig { params(arg0: SchRevisionConflict).returns(SchRevisionConflict) }
    def self.from_sch_revision_conflict(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
