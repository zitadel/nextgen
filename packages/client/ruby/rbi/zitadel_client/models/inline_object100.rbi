# typed: true

module ZitadelClient::Models
  module InlineObject100
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthProjectMismatch)) }
    def self.as_auth_project_mismatch(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_project_mismatch_variant?(arg0); end

    sig { params(arg0: AuthProjectMismatch).returns(AuthProjectMismatch) }
    def self.from_auth_project_mismatch(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthScopeInsufficient)) }
    def self.as_auth_scope_insufficient(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_scope_insufficient_variant?(arg0); end

    sig { params(arg0: AuthScopeInsufficient).returns(AuthScopeInsufficient) }
    def self.from_auth_scope_insufficient(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowdefPermissionDenied)) }
    def self.as_flowdef_permission_denied(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flowdef_permission_denied_variant?(arg0); end

    sig { params(arg0: FlowdefPermissionDenied).returns(FlowdefPermissionDenied) }
    def self.from_flowdef_permission_denied(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SchPermissionDenied)) }
    def self.as_sch_permission_denied(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.sch_permission_denied_variant?(arg0); end

    sig { params(arg0: SchPermissionDenied).returns(SchPermissionDenied) }
    def self.from_sch_permission_denied(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
