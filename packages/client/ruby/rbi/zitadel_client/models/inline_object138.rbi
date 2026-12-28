# typed: true

module ZitadelClient::Models
  module InlineObject138
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(RoleAssignmentNotFound)) }
    def self.as_role_assignment_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.role_assignment_not_found_variant?(arg0); end

    sig { params(arg0: RoleAssignmentNotFound).returns(RoleAssignmentNotFound) }
    def self.from_role_assignment_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(RoleAssignmentPrincipalNotFound)) }
    def self.as_role_assignment_principal_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.role_assignment_principal_not_found_variant?(arg0); end

    sig { params(arg0: RoleAssignmentPrincipalNotFound).returns(RoleAssignmentPrincipalNotFound) }
    def self.from_role_assignment_principal_not_found(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
