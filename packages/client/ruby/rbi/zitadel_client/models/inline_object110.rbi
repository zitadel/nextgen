# typed: true

module ZitadelClient::Models
  module InlineObject110
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ProjLastOwner)) }
    def self.as_proj_last_owner(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.proj_last_owner_variant?(arg0); end

    sig { params(arg0: ProjLastOwner).returns(ProjLastOwner) }
    def self.from_proj_last_owner(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(TeamLastAdmin)) }
    def self.as_team_last_admin(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.team_last_admin_variant?(arg0); end

    sig { params(arg0: TeamLastAdmin).returns(TeamLastAdmin) }
    def self.from_team_last_admin(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(TeamOwnsProject)) }
    def self.as_team_owns_project(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.team_owns_project_variant?(arg0); end

    sig { params(arg0: TeamOwnsProject).returns(TeamOwnsProject) }
    def self.from_team_owns_project(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
