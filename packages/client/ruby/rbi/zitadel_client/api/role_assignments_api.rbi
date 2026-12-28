# typed: true

module ZitadelClient
  module Api
    class RoleAssignmentsApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      CREATE_ROLE_ASSIGNMENT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          create_role_assignment_request: Models::CreateRoleAssignmentRequest,
          options: T.nilable(Options::CreateRoleAssignmentOptions)
        ).returns(Models::RoleAssignment)
      end
      def create_role_assignment(project_id, create_role_assignment_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_role_assignment_request: Models::CreateRoleAssignmentRequest,
          options: T.nilable(Options::CreateRoleAssignmentOptions)
        ).returns(::ZitadelClient::ApiResult[Models::RoleAssignment])
      end
      def create_role_assignment_with_http_info(project_id, create_role_assignment_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_role_assignment_request: Models::CreateRoleAssignmentRequest,
          options: T.nilable(Options::CreateRoleAssignmentOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_role_assignment_with_streaming_response(project_id, create_role_assignment_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_role_assignment_request: Models::CreateRoleAssignmentRequest,
          options: T.nilable(Options::CreateRoleAssignmentOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_role_assignment_as_request(project_id, create_role_assignment_request, options = T.unsafe(nil)); end

      DELETE_ROLE_ASSIGNMENT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          role_assignment_id: String,
          project_id: String,
          options: T.nilable(Options::DeleteRoleAssignmentOptions)
        ).void
      end
      def delete_role_assignment(role_assignment_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          role_assignment_id: String,
          project_id: String,
          options: T.nilable(Options::DeleteRoleAssignmentOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def delete_role_assignment_with_http_info(role_assignment_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          role_assignment_id: String,
          project_id: String,
          options: T.nilable(Options::DeleteRoleAssignmentOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def delete_role_assignment_as_request(role_assignment_id, project_id, options = T.unsafe(nil)); end

      GET_ROLE_ASSIGNMENT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          role_assignment_id: String,
          project_id: String,
          options: T.nilable(Options::GetRoleAssignmentOptions)
        ).returns(Models::RoleAssignment)
      end
      def get_role_assignment(role_assignment_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          role_assignment_id: String,
          project_id: String,
          options: T.nilable(Options::GetRoleAssignmentOptions)
        ).returns(::ZitadelClient::ApiResult[Models::RoleAssignment])
      end
      def get_role_assignment_with_http_info(role_assignment_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          role_assignment_id: String,
          project_id: String,
          options: T.nilable(Options::GetRoleAssignmentOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_role_assignment_with_streaming_response(role_assignment_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          role_assignment_id: String,
          project_id: String,
          options: T.nilable(Options::GetRoleAssignmentOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_role_assignment_as_request(role_assignment_id, project_id, options = T.unsafe(nil)); end

      QUERY_ROLE_ASSIGNMENTS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          query_role_assignments_request: Models::QueryRoleAssignmentsRequest,
          options: T.nilable(Options::QueryRoleAssignmentsOptions)
        ).returns(Models::QueryRoleAssignmentsResponse)
      end
      def query_role_assignments(project_id, query_role_assignments_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_role_assignments_request: Models::QueryRoleAssignmentsRequest,
          options: T.nilable(Options::QueryRoleAssignmentsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::QueryRoleAssignmentsResponse])
      end
      def query_role_assignments_with_http_info(project_id, query_role_assignments_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_role_assignments_request: Models::QueryRoleAssignmentsRequest,
          options: T.nilable(Options::QueryRoleAssignmentsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def query_role_assignments_with_streaming_response(project_id, query_role_assignments_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_role_assignments_request: Models::QueryRoleAssignmentsRequest,
          options: T.nilable(Options::QueryRoleAssignmentsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def query_role_assignments_as_request(project_id, query_role_assignments_request, options = T.unsafe(nil)); end
    end
  end
end
