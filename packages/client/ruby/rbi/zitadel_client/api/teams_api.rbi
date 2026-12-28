# typed: true

module ZitadelClient
  module Api
    class TeamsApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      CREATE_TEAM_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          create_team_request: Models::CreateTeamRequest,
          options: T.nilable(Options::CreateTeamOptions)
        ).returns(Models::TeamResponse)
      end
      def create_team(project_id, create_team_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_team_request: Models::CreateTeamRequest,
          options: T.nilable(Options::CreateTeamOptions)
        ).returns(::ZitadelClient::ApiResult[Models::TeamResponse])
      end
      def create_team_with_http_info(project_id, create_team_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_team_request: Models::CreateTeamRequest,
          options: T.nilable(Options::CreateTeamOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_team_with_streaming_response(project_id, create_team_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_team_request: Models::CreateTeamRequest,
          options: T.nilable(Options::CreateTeamOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_team_as_request(project_id, create_team_request, options = T.unsafe(nil)); end

      CREATE_TEAM_MEMBERSHIP_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          team_id: String,
          create_team_membership_request: Models::CreateTeamMembershipRequest,
          options: T.nilable(Options::CreateTeamMembershipOptions)
        ).returns(Models::TeamMembership)
      end
      def create_team_membership(project_id, team_id, create_team_membership_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          team_id: String,
          create_team_membership_request: Models::CreateTeamMembershipRequest,
          options: T.nilable(Options::CreateTeamMembershipOptions)
        ).returns(::ZitadelClient::ApiResult[Models::TeamMembership])
      end
      def create_team_membership_with_http_info(project_id, team_id, create_team_membership_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          team_id: String,
          create_team_membership_request: Models::CreateTeamMembershipRequest,
          options: T.nilable(Options::CreateTeamMembershipOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_team_membership_with_streaming_response(project_id, team_id, create_team_membership_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          team_id: String,
          create_team_membership_request: Models::CreateTeamMembershipRequest,
          options: T.nilable(Options::CreateTeamMembershipOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_team_membership_as_request(project_id, team_id, create_team_membership_request, options = T.unsafe(nil)); end

      DEACTIVATE_TEAM_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(project_id: String, team_id: String, options: T.nilable(Options::DeactivateTeamOptions)).void }
      def deactivate_team(project_id, team_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          team_id: String,
          options: T.nilable(Options::DeactivateTeamOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def deactivate_team_with_http_info(project_id, team_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          team_id: String,
          options: T.nilable(Options::DeactivateTeamOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def deactivate_team_as_request(project_id, team_id, options = T.unsafe(nil)); end

      DELETE_TEAM_MEMBERSHIP_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          team_id: String,
          user_id: String,
          options: T.nilable(Options::DeleteTeamMembershipOptions)
        ).void
      end
      def delete_team_membership(project_id, team_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          team_id: String,
          user_id: String,
          options: T.nilable(Options::DeleteTeamMembershipOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def delete_team_membership_with_http_info(project_id, team_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          team_id: String,
          user_id: String,
          options: T.nilable(Options::DeleteTeamMembershipOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def delete_team_membership_as_request(project_id, team_id, user_id, options = T.unsafe(nil)); end

      GET_TEAM_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          team_id: String,
          options: T.nilable(Options::GetTeamOptions)
        ).returns(Models::TeamResponse)
      end
      def get_team(project_id, team_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          team_id: String,
          options: T.nilable(Options::GetTeamOptions)
        ).returns(::ZitadelClient::ApiResult[Models::TeamResponse])
      end
      def get_team_with_http_info(project_id, team_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          team_id: String,
          options: T.nilable(Options::GetTeamOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_team_with_streaming_response(project_id, team_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          team_id: String,
          options: T.nilable(Options::GetTeamOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_team_as_request(project_id, team_id, options = T.unsafe(nil)); end

      QUERY_TEAMS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          query_teams_request: Models::QueryTeamsRequest,
          options: T.nilable(Options::QueryTeamsOptions)
        ).returns(Models::QueryTeamsResponse)
      end
      def query_teams(project_id, query_teams_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_teams_request: Models::QueryTeamsRequest,
          options: T.nilable(Options::QueryTeamsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::QueryTeamsResponse])
      end
      def query_teams_with_http_info(project_id, query_teams_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_teams_request: Models::QueryTeamsRequest,
          options: T.nilable(Options::QueryTeamsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def query_teams_with_streaming_response(project_id, query_teams_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_teams_request: Models::QueryTeamsRequest,
          options: T.nilable(Options::QueryTeamsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def query_teams_as_request(project_id, query_teams_request, options = T.unsafe(nil)); end

      UPDATE_TEAM_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          team_id: String,
          update_team_request: Models::UpdateTeamRequest,
          options: T.nilable(Options::UpdateTeamOptions)
        ).returns(Models::TeamResponse)
      end
      def update_team(project_id, team_id, update_team_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          team_id: String,
          update_team_request: Models::UpdateTeamRequest,
          options: T.nilable(Options::UpdateTeamOptions)
        ).returns(::ZitadelClient::ApiResult[Models::TeamResponse])
      end
      def update_team_with_http_info(project_id, team_id, update_team_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          team_id: String,
          update_team_request: Models::UpdateTeamRequest,
          options: T.nilable(Options::UpdateTeamOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def update_team_with_streaming_response(project_id, team_id, update_team_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          team_id: String,
          update_team_request: Models::UpdateTeamRequest,
          options: T.nilable(Options::UpdateTeamOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def update_team_as_request(project_id, team_id, update_team_request, options = T.unsafe(nil)); end
    end
  end
end
