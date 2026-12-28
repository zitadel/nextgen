# typed: true

module ZitadelClient
  module Api
    class ReleasesApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      BUILD_RELEASE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          build_release_request: Models::BuildReleaseRequest,
          options: T.nilable(Options::BuildReleaseOptions)
        ).returns(Models::Release)
      end
      def build_release(project_id, build_release_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          build_release_request: Models::BuildReleaseRequest,
          options: T.nilable(Options::BuildReleaseOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Release])
      end
      def build_release_with_http_info(project_id, build_release_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          build_release_request: Models::BuildReleaseRequest,
          options: T.nilable(Options::BuildReleaseOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def build_release_with_streaming_response(project_id, build_release_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          build_release_request: Models::BuildReleaseRequest,
          options: T.nilable(Options::BuildReleaseOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def build_release_as_request(project_id, build_release_request, options = T.unsafe(nil)); end

      CREATE_RELEASE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          create_release_request: Models::CreateReleaseRequest,
          options: T.nilable(Options::CreateReleaseOptions)
        ).returns(Models::Release)
      end
      def create_release(project_id, create_release_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_release_request: Models::CreateReleaseRequest,
          options: T.nilable(Options::CreateReleaseOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Release])
      end
      def create_release_with_http_info(project_id, create_release_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_release_request: Models::CreateReleaseRequest,
          options: T.nilable(Options::CreateReleaseOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_release_with_streaming_response(project_id, create_release_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_release_request: Models::CreateReleaseRequest,
          options: T.nilable(Options::CreateReleaseOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_release_as_request(project_id, create_release_request, options = T.unsafe(nil)); end

      GET_RELEASE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          release_id: String,
          options: T.nilable(Options::GetReleaseOptions)
        ).returns(Models::Release)
      end
      def get_release(project_id, release_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          release_id: String,
          options: T.nilable(Options::GetReleaseOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Release])
      end
      def get_release_with_http_info(project_id, release_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          release_id: String,
          options: T.nilable(Options::GetReleaseOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_release_with_streaming_response(project_id, release_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          release_id: String,
          options: T.nilable(Options::GetReleaseOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_release_as_request(project_id, release_id, options = T.unsafe(nil)); end

      LIST_RELEASES_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListReleasesOptions)
        ).returns(Models::ListReleasesResponse)
      end
      def list_releases(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListReleasesOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListReleasesResponse])
      end
      def list_releases_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListReleasesOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_releases_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListReleasesOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_releases_as_request(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListReleasesOptions)
        ).returns(::ZitadelClient::Paginator[Models::ReleaseSummary, String])
      end
      def list_releases_pages(project_id, options = T.unsafe(nil)); end

      REVOKE_RELEASE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          release_id: String,
          options: T.nilable(Options::RevokeReleaseOptions)
        ).returns(Models::Release)
      end
      def revoke_release(project_id, release_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          release_id: String,
          options: T.nilable(Options::RevokeReleaseOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Release])
      end
      def revoke_release_with_http_info(project_id, release_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          release_id: String,
          options: T.nilable(Options::RevokeReleaseOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def revoke_release_with_streaming_response(project_id, release_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          release_id: String,
          options: T.nilable(Options::RevokeReleaseOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def revoke_release_as_request(project_id, release_id, options = T.unsafe(nil)); end
    end
  end
end
