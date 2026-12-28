# typed: true

module ZitadelClient
  module Api
    class BrandingApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      GET_BRANDING_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          branding_id: String,
          options: T.nilable(Options::GetBrandingOptions)
        ).returns(Models::BrandingRevisionResponse)
      end
      def get_branding(project_id, branding_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          branding_id: String,
          options: T.nilable(Options::GetBrandingOptions)
        ).returns(::ZitadelClient::ApiResult[Models::BrandingRevisionResponse])
      end
      def get_branding_with_http_info(project_id, branding_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          branding_id: String,
          options: T.nilable(Options::GetBrandingOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_branding_with_streaming_response(project_id, branding_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          branding_id: String,
          options: T.nilable(Options::GetBrandingOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_branding_as_request(project_id, branding_id, options = T.unsafe(nil)); end

      LIST_BRANDING_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListBrandingOptions)
        ).returns(Models::ListBrandingResponse)
      end
      def list_branding(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListBrandingOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListBrandingResponse])
      end
      def list_branding_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListBrandingOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_branding_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListBrandingOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_branding_as_request(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListBrandingOptions)
        ).returns(::ZitadelClient::Paginator[Models::BrandingRevisionSummary, String])
      end
      def list_branding_pages(project_id, options = T.unsafe(nil)); end

      PUBLISH_BRANDING_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          branding: Models::Branding,
          options: T.nilable(Options::PublishBrandingOptions)
        ).returns(Models::BrandingRevisionResponse)
      end
      def publish_branding(project_id, branding, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          branding: Models::Branding,
          options: T.nilable(Options::PublishBrandingOptions)
        ).returns(::ZitadelClient::ApiResult[Models::BrandingRevisionResponse])
      end
      def publish_branding_with_http_info(project_id, branding, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          branding: Models::Branding,
          options: T.nilable(Options::PublishBrandingOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def publish_branding_with_streaming_response(project_id, branding, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          branding: Models::Branding,
          options: T.nilable(Options::PublishBrandingOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def publish_branding_as_request(project_id, branding, options = T.unsafe(nil)); end
    end
  end
end
