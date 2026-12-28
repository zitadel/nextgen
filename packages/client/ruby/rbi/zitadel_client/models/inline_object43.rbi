# typed: true

module ZitadelClient::Models
  module InlineObject43
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(TeamMemberNotFound)) }
    def self.as_team_member_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.team_member_not_found_variant?(arg0); end

    sig { params(arg0: TeamMemberNotFound).returns(TeamMemberNotFound) }
    def self.from_team_member_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(TeamTeamNotFound)) }
    def self.as_team_team_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.team_team_not_found_variant?(arg0); end

    sig { params(arg0: TeamTeamNotFound).returns(TeamTeamNotFound) }
    def self.from_team_team_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(TeamRoleNotFound)) }
    def self.as_team_role_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.team_role_not_found_variant?(arg0); end

    sig { params(arg0: TeamRoleNotFound).returns(TeamRoleNotFound) }
    def self.from_team_role_not_found(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
