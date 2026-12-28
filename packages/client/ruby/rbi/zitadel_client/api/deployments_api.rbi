# typed: true

module ZitadelClient
  module Api
    class DeploymentsApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      CREATE_DEPLOYMENT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          create_deployment_request: Models::CreateDeploymentRequest,
          options: T.nilable(Options::CreateDeploymentOptions)
        ).returns(Models::Deployment)
      end
      def create_deployment(project_id, create_deployment_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_deployment_request: Models::CreateDeploymentRequest,
          options: T.nilable(Options::CreateDeploymentOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Deployment])
      end
      def create_deployment_with_http_info(project_id, create_deployment_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_deployment_request: Models::CreateDeploymentRequest,
          options: T.nilable(Options::CreateDeploymentOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_deployment_with_streaming_response(project_id, create_deployment_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_deployment_request: Models::CreateDeploymentRequest,
          options: T.nilable(Options::CreateDeploymentOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_deployment_as_request(project_id, create_deployment_request, options = T.unsafe(nil)); end

      GET_DEPLOYMENT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          deployment_id: String,
          options: T.nilable(Options::GetDeploymentOptions)
        ).returns(Models::Deployment)
      end
      def get_deployment(project_id, deployment_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          deployment_id: String,
          options: T.nilable(Options::GetDeploymentOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Deployment])
      end
      def get_deployment_with_http_info(project_id, deployment_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          deployment_id: String,
          options: T.nilable(Options::GetDeploymentOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_deployment_with_streaming_response(project_id, deployment_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          deployment_id: String,
          options: T.nilable(Options::GetDeploymentOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_deployment_as_request(project_id, deployment_id, options = T.unsafe(nil)); end

      LIST_DEPLOYMENT_VARIABLES_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          deployment_id: String,
          options: T.nilable(Options::ListDeploymentVariablesOptions)
        ).returns(T::Hash[String, Models::Variable])
      end
      def list_deployment_variables(project_id, deployment_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          deployment_id: String,
          options: T.nilable(Options::ListDeploymentVariablesOptions)
        ).returns(::ZitadelClient::ApiResult[T::Hash[String, Models::Variable]])
      end
      def list_deployment_variables_with_http_info(project_id, deployment_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          deployment_id: String,
          options: T.nilable(Options::ListDeploymentVariablesOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_deployment_variables_with_streaming_response(project_id, deployment_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          deployment_id: String,
          options: T.nilable(Options::ListDeploymentVariablesOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_deployment_variables_as_request(project_id, deployment_id, options = T.unsafe(nil)); end

      LIST_DEPLOYMENTS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListDeploymentsOptions)
        ).returns(Models::ListDeploymentsResponse)
      end
      def list_deployments(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListDeploymentsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListDeploymentsResponse])
      end
      def list_deployments_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListDeploymentsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_deployments_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListDeploymentsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_deployments_as_request(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListDeploymentsOptions)
        ).returns(::ZitadelClient::Paginator[Models::Deployment, String])
      end
      def list_deployments_pages(project_id, options = T.unsafe(nil)); end

      ROLLBACK_DEPLOYMENT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          deployment_id: String,
          rollback_deployment_request: T.nilable(Models::RollbackDeploymentRequest),
          options: T.nilable(Options::RollbackDeploymentOptions)
        ).returns(Models::Deployment)
      end
      def rollback_deployment(project_id, deployment_id, rollback_deployment_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          deployment_id: String,
          rollback_deployment_request: T.nilable(Models::RollbackDeploymentRequest),
          options: T.nilable(Options::RollbackDeploymentOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Deployment])
      end
      def rollback_deployment_with_http_info(project_id, deployment_id, rollback_deployment_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          deployment_id: String,
          rollback_deployment_request: T.nilable(Models::RollbackDeploymentRequest),
          options: T.nilable(Options::RollbackDeploymentOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def rollback_deployment_with_streaming_response(project_id, deployment_id, rollback_deployment_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          deployment_id: String,
          rollback_deployment_request: T.nilable(Models::RollbackDeploymentRequest),
          options: T.nilable(Options::RollbackDeploymentOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def rollback_deployment_as_request(project_id, deployment_id, rollback_deployment_request, options = T.unsafe(nil)); end
    end
  end
end
