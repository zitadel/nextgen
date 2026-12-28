# typed: true

module ZitadelClient::Models
  module InlineObject122
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AppClientIdTaken)) }
    def self.as_app_client_id_taken(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.app_client_id_taken_variant?(arg0); end

    sig { params(arg0: AppClientIdTaken).returns(AppClientIdTaken) }
    def self.from_app_client_id_taken(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AppDeclared)) }
    def self.as_app_declared(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.app_declared_variant?(arg0); end

    sig { params(arg0: AppDeclared).returns(AppDeclared) }
    def self.from_app_declared(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AppRevisionConflict)) }
    def self.as_app_revision_conflict(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.app_revision_conflict_variant?(arg0); end

    sig { params(arg0: AppRevisionConflict).returns(AppRevisionConflict) }
    def self.from_app_revision_conflict(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
