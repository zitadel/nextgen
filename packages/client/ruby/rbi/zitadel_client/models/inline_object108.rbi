# typed: true

module ZitadelClient::Models
  module InlineObject108
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(TeamTeamNotFound)) }
    def self.as_team_team_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.team_team_not_found_variant?(arg0); end

    sig { params(arg0: TeamTeamNotFound).returns(TeamTeamNotFound) }
    def self.from_team_team_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(TeamProjectNotFound)) }
    def self.as_team_project_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.team_project_not_found_variant?(arg0); end

    sig { params(arg0: TeamProjectNotFound).returns(TeamProjectNotFound) }
    def self.from_team_project_not_found(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
