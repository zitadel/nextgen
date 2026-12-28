# typed: true

module ZitadelClient::Models
  module InvitationCreatedPayload
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(InvitationCreatedProjectMemberPayload)) }
    def self.as_invitation_created_project_member_payload(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.invitation_created_project_member_payload_variant?(arg0); end

    sig { params(arg0: InvitationCreatedProjectMemberPayload).returns(InvitationCreatedProjectMemberPayload) }
    def self.from_invitation_created_project_member_payload(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(InvitationCreatedTeamMemberPayload)) }
    def self.as_invitation_created_team_member_payload(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.invitation_created_team_member_payload_variant?(arg0); end

    sig { params(arg0: InvitationCreatedTeamMemberPayload).returns(InvitationCreatedTeamMemberPayload) }
    def self.from_invitation_created_team_member_payload(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
