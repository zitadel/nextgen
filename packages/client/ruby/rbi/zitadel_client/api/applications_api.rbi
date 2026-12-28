# typed: true

module ZitadelClient
  module Api
    class ApplicationsApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      GET_APPLICATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          application_id: String,
          options: T.nilable(Options::GetApplicationOptions)
        ).returns(Models::ApplicationResponse)
      end
      def get_application(project_id, application_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          application_id: String,
          options: T.nilable(Options::GetApplicationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ApplicationResponse])
      end
      def get_application_with_http_info(project_id, application_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          application_id: String,
          options: T.nilable(Options::GetApplicationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_application_with_streaming_response(project_id, application_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          application_id: String,
          options: T.nilable(Options::GetApplicationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_application_as_request(project_id, application_id, options = T.unsafe(nil)); end

      GET_APPLICATION_REVISION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          revision_id: String,
          options: T.nilable(Options::GetApplicationRevisionOptions)
        ).returns(Models::ApplicationResponse)
      end
      def get_application_revision(project_id, revision_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          revision_id: String,
          options: T.nilable(Options::GetApplicationRevisionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ApplicationResponse])
      end
      def get_application_revision_with_http_info(project_id, revision_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          revision_id: String,
          options: T.nilable(Options::GetApplicationRevisionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_application_revision_with_streaming_response(project_id, revision_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          revision_id: String,
          options: T.nilable(Options::GetApplicationRevisionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_application_revision_as_request(project_id, revision_id, options = T.unsafe(nil)); end

      PUBLISH_APPLICATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          create_application_request: Models::CreateApplicationRequest,
          options: T.nilable(Options::PublishApplicationOptions)
        ).returns(Models::CreateApplicationResponse)
      end
      def publish_application(project_id, create_application_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_application_request: Models::CreateApplicationRequest,
          options: T.nilable(Options::PublishApplicationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::CreateApplicationResponse])
      end
      def publish_application_with_http_info(project_id, create_application_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_application_request: Models::CreateApplicationRequest,
          options: T.nilable(Options::PublishApplicationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def publish_application_with_streaming_response(project_id, create_application_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_application_request: Models::CreateApplicationRequest,
          options: T.nilable(Options::PublishApplicationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def publish_application_as_request(project_id, create_application_request, options = T.unsafe(nil)); end

      QUERY_APPLICATIONS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          query_applications_request: Models::QueryApplicationsRequest,
          options: T.nilable(Options::QueryApplicationsOptions)
        ).returns(Models::QueryApplicationsResponse)
      end
      def query_applications(project_id, query_applications_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_applications_request: Models::QueryApplicationsRequest,
          options: T.nilable(Options::QueryApplicationsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::QueryApplicationsResponse])
      end
      def query_applications_with_http_info(project_id, query_applications_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_applications_request: Models::QueryApplicationsRequest,
          options: T.nilable(Options::QueryApplicationsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def query_applications_with_streaming_response(project_id, query_applications_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_applications_request: Models::QueryApplicationsRequest,
          options: T.nilable(Options::QueryApplicationsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def query_applications_as_request(project_id, query_applications_request, options = T.unsafe(nil)); end

      ROTATE_APPLICATION_CLIENT_SECRET_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          application_id: String,
          rotate_client_secret_request: Models::RotateClientSecretRequest,
          options: T.nilable(Options::RotateApplicationClientSecretOptions)
        ).returns(Models::RotateClientSecretResponse)
      end
      def rotate_application_client_secret(project_id, application_id, rotate_client_secret_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          application_id: String,
          rotate_client_secret_request: Models::RotateClientSecretRequest,
          options: T.nilable(Options::RotateApplicationClientSecretOptions)
        ).returns(::ZitadelClient::ApiResult[Models::RotateClientSecretResponse])
      end
      def rotate_application_client_secret_with_http_info(project_id, application_id, rotate_client_secret_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          application_id: String,
          rotate_client_secret_request: Models::RotateClientSecretRequest,
          options: T.nilable(Options::RotateApplicationClientSecretOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def rotate_application_client_secret_with_streaming_response(project_id, application_id, rotate_client_secret_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          application_id: String,
          rotate_client_secret_request: Models::RotateClientSecretRequest,
          options: T.nilable(Options::RotateApplicationClientSecretOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def rotate_application_client_secret_as_request(project_id, application_id, rotate_client_secret_request, options = T.unsafe(nil)); end
    end
  end
end
