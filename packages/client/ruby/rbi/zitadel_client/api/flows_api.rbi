# typed: true

module ZitadelClient
  module Api
    class FlowsApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      CREATE_FLOW_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          create_flow_request: Models::CreateFlowRequest,
          options: T.nilable(Options::CreateFlowOptions)
        ).returns(Models::FlowResponse)
      end
      def create_flow(project_id, create_flow_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_flow_request: Models::CreateFlowRequest,
          options: T.nilable(Options::CreateFlowOptions)
        ).returns(::ZitadelClient::ApiResult[Models::FlowResponse])
      end
      def create_flow_with_http_info(project_id, create_flow_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_flow_request: Models::CreateFlowRequest,
          options: T.nilable(Options::CreateFlowOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_flow_with_streaming_response(project_id, create_flow_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_flow_request: Models::CreateFlowRequest,
          options: T.nilable(Options::CreateFlowOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_flow_as_request(project_id, create_flow_request, options = T.unsafe(nil)); end

      GET_FLOW_STEP_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          flow_id: String,
          options: T.nilable(Options::GetFlowStepOptions)
        ).returns(Models::FlowResponse)
      end
      def get_flow_step(project_id, flow_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          flow_id: String,
          options: T.nilable(Options::GetFlowStepOptions)
        ).returns(::ZitadelClient::ApiResult[Models::FlowResponse])
      end
      def get_flow_step_with_http_info(project_id, flow_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          flow_id: String,
          options: T.nilable(Options::GetFlowStepOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_flow_step_with_streaming_response(project_id, flow_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          flow_id: String,
          options: T.nilable(Options::GetFlowStepOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_flow_step_as_request(project_id, flow_id, options = T.unsafe(nil)); end

      SUBMIT_FLOW_STEP_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          flow_id: String,
          flow_submit_request: Models::FlowSubmitRequest,
          options: T.nilable(Options::SubmitFlowStepOptions)
        ).returns(Models::FlowResponse)
      end
      def submit_flow_step(project_id, flow_id, flow_submit_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          flow_id: String,
          flow_submit_request: Models::FlowSubmitRequest,
          options: T.nilable(Options::SubmitFlowStepOptions)
        ).returns(::ZitadelClient::ApiResult[Models::FlowResponse])
      end
      def submit_flow_step_with_http_info(project_id, flow_id, flow_submit_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          flow_id: String,
          flow_submit_request: Models::FlowSubmitRequest,
          options: T.nilable(Options::SubmitFlowStepOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def submit_flow_step_with_streaming_response(project_id, flow_id, flow_submit_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          flow_id: String,
          flow_submit_request: Models::FlowSubmitRequest,
          options: T.nilable(Options::SubmitFlowStepOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def submit_flow_step_as_request(project_id, flow_id, flow_submit_request, options = T.unsafe(nil)); end
    end
  end
end
