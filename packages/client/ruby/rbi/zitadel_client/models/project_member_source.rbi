# typed: true

module ZitadelClient::Models
  module ProjectMemberSource
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ProjectMemberOwningTeamSource)) }
    def self.as_project_member_owning_team_source(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.project_member_owning_team_source_variant?(arg0); end

    sig { params(arg0: ProjectMemberOwningTeamSource).returns(ProjectMemberOwningTeamSource) }
    def self.from_project_member_owning_team_source(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ProjectMemberRoleAssignmentSource)) }
    def self.as_project_member_role_assignment_source(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.project_member_role_assignment_source_variant?(arg0); end

    sig { params(arg0: ProjectMemberRoleAssignmentSource).returns(ProjectMemberRoleAssignmentSource) }
    def self.from_project_member_role_assignment_source(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
