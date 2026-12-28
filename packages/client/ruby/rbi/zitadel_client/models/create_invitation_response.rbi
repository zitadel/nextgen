# typed: true

module ZitadelClient::Models
  module CreateInvitationResponse
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(CreateInvitationProjectMemberResponse)) }
    def self.as_create_invitation_project_member_response(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.create_invitation_project_member_response_variant?(arg0); end

    sig { params(arg0: CreateInvitationProjectMemberResponse).returns(CreateInvitationProjectMemberResponse) }
    def self.from_create_invitation_project_member_response(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(CreateInvitationTeamMemberResponse)) }
    def self.as_create_invitation_team_member_response(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.create_invitation_team_member_response_variant?(arg0); end

    sig { params(arg0: CreateInvitationTeamMemberResponse).returns(CreateInvitationTeamMemberResponse) }
    def self.from_create_invitation_team_member_response(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
