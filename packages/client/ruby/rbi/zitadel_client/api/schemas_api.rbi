# typed: true

module ZitadelClient
  module Api
    class SchemasApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      GET_SCHEMA_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          schema_id: String,
          project_id: String,
          options: T.nilable(Options::GetSchemaOptions)
        ).returns(Models::Schema)
      end
      def get_schema(schema_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          schema_id: String,
          project_id: String,
          options: T.nilable(Options::GetSchemaOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Schema])
      end
      def get_schema_with_http_info(schema_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          schema_id: String,
          project_id: String,
          options: T.nilable(Options::GetSchemaOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_schema_with_streaming_response(schema_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          schema_id: String,
          project_id: String,
          options: T.nilable(Options::GetSchemaOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_schema_as_request(schema_id, project_id, options = T.unsafe(nil)); end

      LIST_SCHEMAS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListSchemasOptions)
        ).returns(Models::ListSchemasResponse)
      end
      def list_schemas(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListSchemasOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListSchemasResponse])
      end
      def list_schemas_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListSchemasOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_schemas_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListSchemasOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_schemas_as_request(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListSchemasOptions)
        ).returns(::ZitadelClient::Paginator[Models::Schema, String])
      end
      def list_schemas_pages(project_id, options = T.unsafe(nil)); end

      PUBLISH_SCHEMA_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          publish_schema_request: Models::PublishSchemaRequest,
          options: T.nilable(Options::PublishSchemaOptions)
        ).returns(Models::Schema)
      end
      def publish_schema(project_id, publish_schema_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          publish_schema_request: Models::PublishSchemaRequest,
          options: T.nilable(Options::PublishSchemaOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Schema])
      end
      def publish_schema_with_http_info(project_id, publish_schema_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          publish_schema_request: Models::PublishSchemaRequest,
          options: T.nilable(Options::PublishSchemaOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def publish_schema_with_streaming_response(project_id, publish_schema_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          publish_schema_request: Models::PublishSchemaRequest,
          options: T.nilable(Options::PublishSchemaOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def publish_schema_as_request(project_id, publish_schema_request, options = T.unsafe(nil)); end
    end
  end
end
