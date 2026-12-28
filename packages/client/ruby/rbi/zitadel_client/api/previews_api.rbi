# typed: true

module ZitadelClient
  module Api
    class PreviewsApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      LIST_PROJECT_PREVIEWS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListProjectPreviewsOptions)
        ).returns(Models::ListPreviewsResponse)
      end
      def list_project_previews(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListProjectPreviewsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListPreviewsResponse])
      end
      def list_project_previews_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListProjectPreviewsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_project_previews_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListProjectPreviewsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_project_previews_as_request(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListProjectPreviewsOptions)
        ).returns(::ZitadelClient::Paginator[Models::Preview, String])
      end
      def list_project_previews_pages(project_id, options = T.unsafe(nil)); end

      REMOVE_PROJECT_PREVIEW_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          remove_preview_request: Models::RemovePreviewRequest,
          options: T.nilable(Options::RemoveProjectPreviewOptions)
        ).void
      end
      def remove_project_preview(project_id, remove_preview_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          remove_preview_request: Models::RemovePreviewRequest,
          options: T.nilable(Options::RemoveProjectPreviewOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def remove_project_preview_with_http_info(project_id, remove_preview_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          remove_preview_request: Models::RemovePreviewRequest,
          options: T.nilable(Options::RemoveProjectPreviewOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def remove_project_preview_as_request(project_id, remove_preview_request, options = T.unsafe(nil)); end
    end
  end
end
