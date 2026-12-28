# typed: true

module ZitadelClient
  module Api
    class ProjectsApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      ADD_PROJECT_ORIGIN_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          project_origin: Models::ProjectOrigin,
          options: T.nilable(Options::AddProjectOriginOptions)
        ).returns(Models::AddOriginResponse)
      end
      def add_project_origin(project_id, project_origin, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          project_origin: Models::ProjectOrigin,
          options: T.nilable(Options::AddProjectOriginOptions)
        ).returns(::ZitadelClient::ApiResult[Models::AddOriginResponse])
      end
      def add_project_origin_with_http_info(project_id, project_origin, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          project_origin: Models::ProjectOrigin,
          options: T.nilable(Options::AddProjectOriginOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def add_project_origin_with_streaming_response(project_id, project_origin, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          project_origin: Models::ProjectOrigin,
          options: T.nilable(Options::AddProjectOriginOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def add_project_origin_as_request(project_id, project_origin, options = T.unsafe(nil)); end

      COMPLETE_PROJECT_CLAIM_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          complete_claim_request: Models::CompleteClaimRequest,
          options: T.nilable(Options::CompleteProjectClaimOptions)
        ).returns(Models::CompleteClaimResponse)
      end
      def complete_project_claim(project_id, complete_claim_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          complete_claim_request: Models::CompleteClaimRequest,
          options: T.nilable(Options::CompleteProjectClaimOptions)
        ).returns(::ZitadelClient::ApiResult[Models::CompleteClaimResponse])
      end
      def complete_project_claim_with_http_info(project_id, complete_claim_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          complete_claim_request: Models::CompleteClaimRequest,
          options: T.nilable(Options::CompleteProjectClaimOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def complete_project_claim_with_streaming_response(project_id, complete_claim_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          complete_claim_request: Models::CompleteClaimRequest,
          options: T.nilable(Options::CompleteProjectClaimOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def complete_project_claim_as_request(project_id, complete_claim_request, options = T.unsafe(nil)); end

      CREATE_PROJECT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          create_project_request: Models::CreateProjectRequest,
          options: T.nilable(Options::CreateProjectOptions)
        ).returns(Models::CreateProjectResponse)
      end
      def create_project(create_project_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_project_request: Models::CreateProjectRequest,
          options: T.nilable(Options::CreateProjectOptions)
        ).returns(::ZitadelClient::ApiResult[Models::CreateProjectResponse])
      end
      def create_project_with_http_info(create_project_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_project_request: Models::CreateProjectRequest,
          options: T.nilable(Options::CreateProjectOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_project_with_streaming_response(create_project_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_project_request: Models::CreateProjectRequest,
          options: T.nilable(Options::CreateProjectOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_project_as_request(create_project_request, options = T.unsafe(nil)); end

      CREATE_PROJECT_CLAIM_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::CreateProjectClaimOptions)
        ).returns(Models::InitClaimResponse)
      end
      def create_project_claim(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::CreateProjectClaimOptions)
        ).returns(::ZitadelClient::ApiResult[Models::InitClaimResponse])
      end
      def create_project_claim_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::CreateProjectClaimOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_project_claim_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::CreateProjectClaimOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_project_claim_as_request(project_id, options = T.unsafe(nil)); end

      GET_PROJECT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetProjectOptions)
        ).returns(Models::ProjectDetailResponse)
      end
      def get_project(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetProjectOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ProjectDetailResponse])
      end
      def get_project_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetProjectOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_project_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetProjectOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_project_as_request(project_id, options = T.unsafe(nil)); end

      GET_PROJECT_CLAIM_STATUS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: Options::GetProjectClaimStatusOptions
        ).returns(Models::ClaimStatusResponse)
      end
      def get_project_claim_status(project_id, options); end

      sig do
        params(
          project_id: String,
          options: Options::GetProjectClaimStatusOptions
        ).returns(::ZitadelClient::ApiResult[Models::ClaimStatusResponse])
      end
      def get_project_claim_status_with_http_info(project_id, options); end

      sig do
        params(
          project_id: String,
          options: Options::GetProjectClaimStatusOptions
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_project_claim_status_with_streaming_response(project_id, options); end

      sig do
        params(
          project_id: String,
          options: Options::GetProjectClaimStatusOptions
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_project_claim_status_as_request(project_id, options); end

      GET_PROJECT_CLAIM_WINDOW_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: Options::GetProjectClaimWindowOptions
        ).returns(Models::ClaimWindowResponse)
      end
      def get_project_claim_window(project_id, options); end

      sig do
        params(
          project_id: String,
          options: Options::GetProjectClaimWindowOptions
        ).returns(::ZitadelClient::ApiResult[Models::ClaimWindowResponse])
      end
      def get_project_claim_window_with_http_info(project_id, options); end

      sig do
        params(
          project_id: String,
          options: Options::GetProjectClaimWindowOptions
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_project_claim_window_with_streaming_response(project_id, options); end

      sig do
        params(
          project_id: String,
          options: Options::GetProjectClaimWindowOptions
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_project_claim_window_as_request(project_id, options); end

      LIST_MY_PROJECTS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::ListMyProjectsOptions)).returns(Models::ListMyProjectsResponse) }
      def list_my_projects(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListMyProjectsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListMyProjectsResponse])
      end
      def list_my_projects_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListMyProjectsOptions)).returns(::ZitadelClient::ByteStream) }
      def list_my_projects_with_streaming_response(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListMyProjectsOptions)).returns(::ZitadelClient::BuiltRequest) }
      def list_my_projects_as_request(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListMyProjectsOptions)
        ).returns(::ZitadelClient::Paginator[Models::ProjectResponse, String])
      end
      def list_my_projects_pages(options = T.unsafe(nil)); end

      LIST_PROJECT_MEMBERS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListProjectMembersOptions)
        ).returns(Models::ListProjectMembersResponse)
      end
      def list_project_members(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListProjectMembersOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListProjectMembersResponse])
      end
      def list_project_members_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListProjectMembersOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_project_members_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListProjectMembersOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_project_members_as_request(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListProjectMembersOptions)
        ).returns(::ZitadelClient::Paginator[Models::ProjectMember, String])
      end
      def list_project_members_pages(project_id, options = T.unsafe(nil)); end

      QUERY_PROJECTS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          query_projects_request: Models::QueryProjectsRequest,
          options: T.nilable(Options::QueryProjectsOptions)
        ).returns(Models::QueryProjectsResponse)
      end
      def query_projects(query_projects_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_projects_request: Models::QueryProjectsRequest,
          options: T.nilable(Options::QueryProjectsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::QueryProjectsResponse])
      end
      def query_projects_with_http_info(query_projects_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_projects_request: Models::QueryProjectsRequest,
          options: T.nilable(Options::QueryProjectsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def query_projects_with_streaming_response(query_projects_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_projects_request: Models::QueryProjectsRequest,
          options: T.nilable(Options::QueryProjectsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def query_projects_as_request(query_projects_request, options = T.unsafe(nil)); end

      REMOVE_PROJECT_ORIGIN_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          remove_project_origin_request: Models::RemoveProjectOriginRequest,
          options: T.nilable(Options::RemoveProjectOriginOptions)
        ).void
      end
      def remove_project_origin(project_id, remove_project_origin_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          remove_project_origin_request: Models::RemoveProjectOriginRequest,
          options: T.nilable(Options::RemoveProjectOriginOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def remove_project_origin_with_http_info(project_id, remove_project_origin_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          remove_project_origin_request: Models::RemoveProjectOriginRequest,
          options: T.nilable(Options::RemoveProjectOriginOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def remove_project_origin_as_request(project_id, remove_project_origin_request, options = T.unsafe(nil)); end

      UPDATE_PROJECT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          patch_project_request: Models::PatchProjectRequest,
          options: T.nilable(Options::UpdateProjectOptions)
        ).returns(Models::ProjectDetailResponse)
      end
      def update_project(project_id, patch_project_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          patch_project_request: Models::PatchProjectRequest,
          options: T.nilable(Options::UpdateProjectOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ProjectDetailResponse])
      end
      def update_project_with_http_info(project_id, patch_project_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          patch_project_request: Models::PatchProjectRequest,
          options: T.nilable(Options::UpdateProjectOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def update_project_with_streaming_response(project_id, patch_project_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          patch_project_request: Models::PatchProjectRequest,
          options: T.nilable(Options::UpdateProjectOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def update_project_as_request(project_id, patch_project_request, options = T.unsafe(nil)); end
    end
  end
end
