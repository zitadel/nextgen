# typed: true

module ZitadelClient::Models
  module Invitation
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(InvitationProjectMember)) }
    def self.as_invitation_project_member(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.invitation_project_member_variant?(arg0); end

    sig { params(arg0: InvitationProjectMember).returns(InvitationProjectMember) }
    def self.from_invitation_project_member(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(InvitationTeamMember)) }
    def self.as_invitation_team_member(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.invitation_team_member_variant?(arg0); end

    sig { params(arg0: InvitationTeamMember).returns(InvitationTeamMember) }
    def self.from_invitation_team_member(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
