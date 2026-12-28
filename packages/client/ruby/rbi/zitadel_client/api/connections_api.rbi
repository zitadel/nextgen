# typed: true

module ZitadelClient
  module Api
    class ConnectionsApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      GET_CONNECTION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          connection_id: String,
          options: T.nilable(Options::GetConnectionOptions)
        ).returns(Models::ConnectionResponse)
      end
      def get_connection(project_id, connection_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          connection_id: String,
          options: T.nilable(Options::GetConnectionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ConnectionResponse])
      end
      def get_connection_with_http_info(project_id, connection_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          connection_id: String,
          options: T.nilable(Options::GetConnectionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_connection_with_streaming_response(project_id, connection_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          connection_id: String,
          options: T.nilable(Options::GetConnectionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_connection_as_request(project_id, connection_id, options = T.unsafe(nil)); end

      GET_CONNECTION_REVISION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          revision_id: String,
          options: T.nilable(Options::GetConnectionRevisionOptions)
        ).returns(Models::ConnectionResponse)
      end
      def get_connection_revision(project_id, revision_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          revision_id: String,
          options: T.nilable(Options::GetConnectionRevisionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ConnectionResponse])
      end
      def get_connection_revision_with_http_info(project_id, revision_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          revision_id: String,
          options: T.nilable(Options::GetConnectionRevisionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_connection_revision_with_streaming_response(project_id, revision_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          revision_id: String,
          options: T.nilable(Options::GetConnectionRevisionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_connection_revision_as_request(project_id, revision_id, options = T.unsafe(nil)); end

      LIST_CONNECTION_REVISIONS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          connection_id: String,
          options: T.nilable(Options::ListConnectionRevisionsOptions)
        ).returns(Models::ListConnectionRevisionsResponse)
      end
      def list_connection_revisions(project_id, connection_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          connection_id: String,
          options: T.nilable(Options::ListConnectionRevisionsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListConnectionRevisionsResponse])
      end
      def list_connection_revisions_with_http_info(project_id, connection_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          connection_id: String,
          options: T.nilable(Options::ListConnectionRevisionsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_connection_revisions_with_streaming_response(project_id, connection_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          connection_id: String,
          options: T.nilable(Options::ListConnectionRevisionsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_connection_revisions_as_request(project_id, connection_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          connection_id: String,
          options: T.nilable(Options::ListConnectionRevisionsOptions)
        ).returns(::ZitadelClient::Paginator[Models::ConnectionResponse, String])
      end
      def list_connection_revisions_pages(project_id, connection_id, options = T.unsafe(nil)); end

      PUBLISH_CONNECTION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          publish_connection_request: Models::PublishConnectionRequest,
          options: T.nilable(Options::PublishConnectionOptions)
        ).returns(Models::ConnectionResponse)
      end
      def publish_connection(project_id, publish_connection_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          publish_connection_request: Models::PublishConnectionRequest,
          options: T.nilable(Options::PublishConnectionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ConnectionResponse])
      end
      def publish_connection_with_http_info(project_id, publish_connection_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          publish_connection_request: Models::PublishConnectionRequest,
          options: T.nilable(Options::PublishConnectionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def publish_connection_with_streaming_response(project_id, publish_connection_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          publish_connection_request: Models::PublishConnectionRequest,
          options: T.nilable(Options::PublishConnectionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def publish_connection_as_request(project_id, publish_connection_request, options = T.unsafe(nil)); end

      QUERY_CONNECTIONS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          query_connections_request: Models::QueryConnectionsRequest,
          options: T.nilable(Options::QueryConnectionsOptions)
        ).returns(Models::QueryConnectionsResponse)
      end
      def query_connections(project_id, query_connections_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_connections_request: Models::QueryConnectionsRequest,
          options: T.nilable(Options::QueryConnectionsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::QueryConnectionsResponse])
      end
      def query_connections_with_http_info(project_id, query_connections_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_connections_request: Models::QueryConnectionsRequest,
          options: T.nilable(Options::QueryConnectionsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def query_connections_with_streaming_response(project_id, query_connections_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_connections_request: Models::QueryConnectionsRequest,
          options: T.nilable(Options::QueryConnectionsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def query_connections_as_request(project_id, query_connections_request, options = T.unsafe(nil)); end
    end
  end
end
