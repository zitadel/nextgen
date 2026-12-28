# typed: true

module ZitadelClient
  module Api
    class FlowDefinitionsApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      GET_FLOW_DEFINITION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          flow_definition_id: String,
          options: T.nilable(Options::GetFlowDefinitionOptions)
        ).returns(Models::FlowDefinitionResponse)
      end
      def get_flow_definition(project_id, flow_definition_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          flow_definition_id: String,
          options: T.nilable(Options::GetFlowDefinitionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::FlowDefinitionResponse])
      end
      def get_flow_definition_with_http_info(project_id, flow_definition_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          flow_definition_id: String,
          options: T.nilable(Options::GetFlowDefinitionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_flow_definition_with_streaming_response(project_id, flow_definition_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          flow_definition_id: String,
          options: T.nilable(Options::GetFlowDefinitionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_flow_definition_as_request(project_id, flow_definition_id, options = T.unsafe(nil)); end

      LIST_FLOW_DEFINITIONS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListFlowDefinitionsOptions)
        ).returns(Models::FlowDefinitionListResponse)
      end
      def list_flow_definitions(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListFlowDefinitionsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::FlowDefinitionListResponse])
      end
      def list_flow_definitions_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListFlowDefinitionsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_flow_definitions_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListFlowDefinitionsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_flow_definitions_as_request(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListFlowDefinitionsOptions)
        ).returns(::ZitadelClient::Paginator[Models::FlowDefinitionResponse, String])
      end
      def list_flow_definitions_pages(project_id, options = T.unsafe(nil)); end

      PUBLISH_FLOW_DEFINITION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          create_flow_definition_request: Models::CreateFlowDefinitionRequest,
          options: T.nilable(Options::PublishFlowDefinitionOptions)
        ).returns(Models::FlowDefinitionResponse)
      end
      def publish_flow_definition(project_id, create_flow_definition_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_flow_definition_request: Models::CreateFlowDefinitionRequest,
          options: T.nilable(Options::PublishFlowDefinitionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::FlowDefinitionResponse])
      end
      def publish_flow_definition_with_http_info(project_id, create_flow_definition_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_flow_definition_request: Models::CreateFlowDefinitionRequest,
          options: T.nilable(Options::PublishFlowDefinitionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def publish_flow_definition_with_streaming_response(project_id, create_flow_definition_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_flow_definition_request: Models::CreateFlowDefinitionRequest,
          options: T.nilable(Options::PublishFlowDefinitionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def publish_flow_definition_as_request(project_id, create_flow_definition_request, options = T.unsafe(nil)); end
    end
  end
end
