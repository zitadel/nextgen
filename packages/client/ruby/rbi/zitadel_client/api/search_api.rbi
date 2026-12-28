# typed: true

module ZitadelClient
  module Api
    class SearchApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      SEARCH_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          search_request: Models::SearchRequest,
          options: T.nilable(Options::SearchOptions)
        ).returns(Models::SearchResponse)
      end
      def search(search_request, options = T.unsafe(nil)); end

      sig do
        params(
          search_request: Models::SearchRequest,
          options: T.nilable(Options::SearchOptions)
        ).returns(::ZitadelClient::ApiResult[Models::SearchResponse])
      end
      def search_with_http_info(search_request, options = T.unsafe(nil)); end

      sig do
        params(
          search_request: Models::SearchRequest,
          options: T.nilable(Options::SearchOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def search_with_streaming_response(search_request, options = T.unsafe(nil)); end

      sig do
        params(
          search_request: Models::SearchRequest,
          options: T.nilable(Options::SearchOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def search_as_request(search_request, options = T.unsafe(nil)); end
    end
  end
end
