# typed: true

module ZitadelClient::Models
  module InvitationLookupResponse
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(InvitationLookupProjectMemberResponse)) }
    def self.as_invitation_lookup_project_member_response(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.invitation_lookup_project_member_response_variant?(arg0); end

    sig { params(arg0: InvitationLookupProjectMemberResponse).returns(InvitationLookupProjectMemberResponse) }
    def self.from_invitation_lookup_project_member_response(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(InvitationLookupTeamMemberResponse)) }
    def self.as_invitation_lookup_team_member_response(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.invitation_lookup_team_member_response_variant?(arg0); end

    sig { params(arg0: InvitationLookupTeamMemberResponse).returns(InvitationLookupTeamMemberResponse) }
    def self.from_invitation_lookup_team_member_response(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
