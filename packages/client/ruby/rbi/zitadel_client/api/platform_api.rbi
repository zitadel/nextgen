# typed: true

module ZitadelClient
  module Api
    class PlatformApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      ADD_PLATFORM_ORIGIN_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_origin: Models::ProjectOrigin,
          options: T.nilable(Options::AddPlatformOriginOptions)
        ).returns(Models::AddOriginResponse)
      end
      def add_platform_origin(project_origin, options = T.unsafe(nil)); end

      sig do
        params(
          project_origin: Models::ProjectOrigin,
          options: T.nilable(Options::AddPlatformOriginOptions)
        ).returns(::ZitadelClient::ApiResult[Models::AddOriginResponse])
      end
      def add_platform_origin_with_http_info(project_origin, options = T.unsafe(nil)); end

      sig do
        params(
          project_origin: Models::ProjectOrigin,
          options: T.nilable(Options::AddPlatformOriginOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def add_platform_origin_with_streaming_response(project_origin, options = T.unsafe(nil)); end

      sig do
        params(
          project_origin: Models::ProjectOrigin,
          options: T.nilable(Options::AddPlatformOriginOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def add_platform_origin_as_request(project_origin, options = T.unsafe(nil)); end

      BUILD_PLATFORM_RELEASE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          build_release_request: Models::BuildReleaseRequest,
          options: T.nilable(Options::BuildPlatformReleaseOptions)
        ).returns(Models::Release)
      end
      def build_platform_release(build_release_request, options = T.unsafe(nil)); end

      sig do
        params(
          build_release_request: Models::BuildReleaseRequest,
          options: T.nilable(Options::BuildPlatformReleaseOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Release])
      end
      def build_platform_release_with_http_info(build_release_request, options = T.unsafe(nil)); end

      sig do
        params(
          build_release_request: Models::BuildReleaseRequest,
          options: T.nilable(Options::BuildPlatformReleaseOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def build_platform_release_with_streaming_response(build_release_request, options = T.unsafe(nil)); end

      sig do
        params(
          build_release_request: Models::BuildReleaseRequest,
          options: T.nilable(Options::BuildPlatformReleaseOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def build_platform_release_as_request(build_release_request, options = T.unsafe(nil)); end

      CREATE_PLATFORM_ADMIN_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          create_platform_admin_request: Models::CreatePlatformAdminRequest,
          options: T.nilable(Options::CreatePlatformAdminOptions)
        ).returns(Models::PlatformAdmin)
      end
      def create_platform_admin(create_platform_admin_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_platform_admin_request: Models::CreatePlatformAdminRequest,
          options: T.nilable(Options::CreatePlatformAdminOptions)
        ).returns(::ZitadelClient::ApiResult[Models::PlatformAdmin])
      end
      def create_platform_admin_with_http_info(create_platform_admin_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_platform_admin_request: Models::CreatePlatformAdminRequest,
          options: T.nilable(Options::CreatePlatformAdminOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_platform_admin_with_streaming_response(create_platform_admin_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_platform_admin_request: Models::CreatePlatformAdminRequest,
          options: T.nilable(Options::CreatePlatformAdminOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_platform_admin_as_request(create_platform_admin_request, options = T.unsafe(nil)); end

      CREATE_PLATFORM_AUTH_ATTEMPT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          create_auth_attempt_request: Models::CreateAuthAttemptRequest,
          options: T.nilable(Options::CreatePlatformAuthAttemptOptions)
        ).returns(Models::AuthAttemptResponse)
      end
      def create_platform_auth_attempt(create_auth_attempt_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_auth_attempt_request: Models::CreateAuthAttemptRequest,
          options: T.nilable(Options::CreatePlatformAuthAttemptOptions)
        ).returns(::ZitadelClient::ApiResult[Models::AuthAttemptResponse])
      end
      def create_platform_auth_attempt_with_http_info(create_auth_attempt_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_auth_attempt_request: Models::CreateAuthAttemptRequest,
          options: T.nilable(Options::CreatePlatformAuthAttemptOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_platform_auth_attempt_with_streaming_response(create_auth_attempt_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_auth_attempt_request: Models::CreateAuthAttemptRequest,
          options: T.nilable(Options::CreatePlatformAuthAttemptOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_platform_auth_attempt_as_request(create_auth_attempt_request, options = T.unsafe(nil)); end

      CREATE_PLATFORM_AUTH_ATTEMPT_CHALLENGE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          attempt_id: String,
          issue_challenge_request: Models::IssueChallengeRequest,
          options: T.nilable(Options::CreatePlatformAuthAttemptChallengeOptions)
        ).returns(Models::ChallengeResponse)
      end
      def create_platform_auth_attempt_challenge(attempt_id, issue_challenge_request, options = T.unsafe(nil)); end

      sig do
        params(
          attempt_id: String,
          issue_challenge_request: Models::IssueChallengeRequest,
          options: T.nilable(Options::CreatePlatformAuthAttemptChallengeOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ChallengeResponse])
      end
      def create_platform_auth_attempt_challenge_with_http_info(attempt_id, issue_challenge_request, options = T.unsafe(nil)); end

      sig do
        params(
          attempt_id: String,
          issue_challenge_request: Models::IssueChallengeRequest,
          options: T.nilable(Options::CreatePlatformAuthAttemptChallengeOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_platform_auth_attempt_challenge_with_streaming_response(attempt_id, issue_challenge_request, options = T.unsafe(nil)); end

      sig do
        params(
          attempt_id: String,
          issue_challenge_request: Models::IssueChallengeRequest,
          options: T.nilable(Options::CreatePlatformAuthAttemptChallengeOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_platform_auth_attempt_challenge_as_request(attempt_id, issue_challenge_request, options = T.unsafe(nil)); end

      CREATE_PLATFORM_AUTH_ATTEMPT_HANDOFF_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          attempt_id: String,
          options: T.nilable(Options::CreatePlatformAuthAttemptHandoffOptions)
        ).returns(Models::HandoffResponse)
      end
      def create_platform_auth_attempt_handoff(attempt_id, options = T.unsafe(nil)); end

      sig do
        params(
          attempt_id: String,
          options: T.nilable(Options::CreatePlatformAuthAttemptHandoffOptions)
        ).returns(::ZitadelClient::ApiResult[Models::HandoffResponse])
      end
      def create_platform_auth_attempt_handoff_with_http_info(attempt_id, options = T.unsafe(nil)); end

      sig do
        params(
          attempt_id: String,
          options: T.nilable(Options::CreatePlatformAuthAttemptHandoffOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_platform_auth_attempt_handoff_with_streaming_response(attempt_id, options = T.unsafe(nil)); end

      sig do
        params(
          attempt_id: String,
          options: T.nilable(Options::CreatePlatformAuthAttemptHandoffOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_platform_auth_attempt_handoff_as_request(attempt_id, options = T.unsafe(nil)); end

      CREATE_PLATFORM_DEPLOYMENT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          create_deployment_request: Models::CreateDeploymentRequest,
          options: T.nilable(Options::CreatePlatformDeploymentOptions)
        ).returns(Models::Deployment)
      end
      def create_platform_deployment(create_deployment_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_deployment_request: Models::CreateDeploymentRequest,
          options: T.nilable(Options::CreatePlatformDeploymentOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Deployment])
      end
      def create_platform_deployment_with_http_info(create_deployment_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_deployment_request: Models::CreateDeploymentRequest,
          options: T.nilable(Options::CreatePlatformDeploymentOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_platform_deployment_with_streaming_response(create_deployment_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_deployment_request: Models::CreateDeploymentRequest,
          options: T.nilable(Options::CreatePlatformDeploymentOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_platform_deployment_as_request(create_deployment_request, options = T.unsafe(nil)); end

      CREATE_PLATFORM_FLOW_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          create_flow_request: Models::CreateFlowRequest,
          options: T.nilable(Options::CreatePlatformFlowOptions)
        ).returns(Models::FlowResponse)
      end
      def create_platform_flow(create_flow_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_flow_request: Models::CreateFlowRequest,
          options: T.nilable(Options::CreatePlatformFlowOptions)
        ).returns(::ZitadelClient::ApiResult[Models::FlowResponse])
      end
      def create_platform_flow_with_http_info(create_flow_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_flow_request: Models::CreateFlowRequest,
          options: T.nilable(Options::CreatePlatformFlowOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_platform_flow_with_streaming_response(create_flow_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_flow_request: Models::CreateFlowRequest,
          options: T.nilable(Options::CreatePlatformFlowOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_platform_flow_as_request(create_flow_request, options = T.unsafe(nil)); end

      CREATE_PLATFORM_RELEASE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          create_release_request: Models::CreateReleaseRequest,
          options: T.nilable(Options::CreatePlatformReleaseOptions)
        ).returns(Models::Release)
      end
      def create_platform_release(create_release_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_release_request: Models::CreateReleaseRequest,
          options: T.nilable(Options::CreatePlatformReleaseOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Release])
      end
      def create_platform_release_with_http_info(create_release_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_release_request: Models::CreateReleaseRequest,
          options: T.nilable(Options::CreatePlatformReleaseOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_platform_release_with_streaming_response(create_release_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_release_request: Models::CreateReleaseRequest,
          options: T.nilable(Options::CreatePlatformReleaseOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_platform_release_as_request(create_release_request, options = T.unsafe(nil)); end

      DELETE_PLATFORM_ADMIN_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(user_id: String, options: T.nilable(Options::DeletePlatformAdminOptions)).void }
      def delete_platform_admin(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::DeletePlatformAdminOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def delete_platform_admin_with_http_info(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::DeletePlatformAdminOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def delete_platform_admin_as_request(user_id, options = T.unsafe(nil)); end

      DELETE_PLATFORM_VARIABLE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(variable_name: String, options: T.nilable(Options::DeletePlatformVariableOptions)).void }
      def delete_platform_variable(variable_name, options = T.unsafe(nil)); end

      sig do
        params(
          variable_name: String,
          options: T.nilable(Options::DeletePlatformVariableOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def delete_platform_variable_with_http_info(variable_name, options = T.unsafe(nil)); end

      sig do
        params(
          variable_name: String,
          options: T.nilable(Options::DeletePlatformVariableOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def delete_platform_variable_as_request(variable_name, options = T.unsafe(nil)); end

      EVALUATE_PLATFORM_POLICY_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          evaluate_policy_request: Models::EvaluatePolicyRequest,
          options: T.nilable(Options::EvaluatePlatformPolicyOptions)
        ).returns(Models::EvaluatePolicyResponse)
      end
      def evaluate_platform_policy(evaluate_policy_request, options = T.unsafe(nil)); end

      sig do
        params(
          evaluate_policy_request: Models::EvaluatePolicyRequest,
          options: T.nilable(Options::EvaluatePlatformPolicyOptions)
        ).returns(::ZitadelClient::ApiResult[Models::EvaluatePolicyResponse])
      end
      def evaluate_platform_policy_with_http_info(evaluate_policy_request, options = T.unsafe(nil)); end

      sig do
        params(
          evaluate_policy_request: Models::EvaluatePolicyRequest,
          options: T.nilable(Options::EvaluatePlatformPolicyOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def evaluate_platform_policy_with_streaming_response(evaluate_policy_request, options = T.unsafe(nil)); end

      sig do
        params(
          evaluate_policy_request: Models::EvaluatePolicyRequest,
          options: T.nilable(Options::EvaluatePlatformPolicyOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def evaluate_platform_policy_as_request(evaluate_policy_request, options = T.unsafe(nil)); end

      GET_PLATFORM_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::GetPlatformOptions)).returns(Models::ProjectDetailResponse) }
      def get_platform(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::GetPlatformOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ProjectDetailResponse])
      end
      def get_platform_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::GetPlatformOptions)).returns(::ZitadelClient::ByteStream) }
      def get_platform_with_streaming_response(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::GetPlatformOptions)).returns(::ZitadelClient::BuiltRequest) }
      def get_platform_as_request(options = T.unsafe(nil)); end

      GET_PLATFORM_APPLICATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          application_id: String,
          options: T.nilable(Options::GetPlatformApplicationOptions)
        ).returns(Models::ApplicationResponse)
      end
      def get_platform_application(application_id, options = T.unsafe(nil)); end

      sig do
        params(
          application_id: String,
          options: T.nilable(Options::GetPlatformApplicationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ApplicationResponse])
      end
      def get_platform_application_with_http_info(application_id, options = T.unsafe(nil)); end

      sig do
        params(
          application_id: String,
          options: T.nilable(Options::GetPlatformApplicationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_application_with_streaming_response(application_id, options = T.unsafe(nil)); end

      sig do
        params(
          application_id: String,
          options: T.nilable(Options::GetPlatformApplicationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_application_as_request(application_id, options = T.unsafe(nil)); end

      GET_PLATFORM_APPLICATION_REVISION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          revision_id: String,
          options: T.nilable(Options::GetPlatformApplicationRevisionOptions)
        ).returns(Models::ApplicationResponse)
      end
      def get_platform_application_revision(revision_id, options = T.unsafe(nil)); end

      sig do
        params(
          revision_id: String,
          options: T.nilable(Options::GetPlatformApplicationRevisionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ApplicationResponse])
      end
      def get_platform_application_revision_with_http_info(revision_id, options = T.unsafe(nil)); end

      sig do
        params(
          revision_id: String,
          options: T.nilable(Options::GetPlatformApplicationRevisionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_application_revision_with_streaming_response(revision_id, options = T.unsafe(nil)); end

      sig do
        params(
          revision_id: String,
          options: T.nilable(Options::GetPlatformApplicationRevisionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_application_revision_as_request(revision_id, options = T.unsafe(nil)); end

      GET_PLATFORM_AUTH_ATTEMPT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          attempt_id: String,
          options: T.nilable(Options::GetPlatformAuthAttemptOptions)
        ).returns(Models::AuthAttemptResponse)
      end
      def get_platform_auth_attempt(attempt_id, options = T.unsafe(nil)); end

      sig do
        params(
          attempt_id: String,
          options: T.nilable(Options::GetPlatformAuthAttemptOptions)
        ).returns(::ZitadelClient::ApiResult[Models::AuthAttemptResponse])
      end
      def get_platform_auth_attempt_with_http_info(attempt_id, options = T.unsafe(nil)); end

      sig do
        params(
          attempt_id: String,
          options: T.nilable(Options::GetPlatformAuthAttemptOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_auth_attempt_with_streaming_response(attempt_id, options = T.unsafe(nil)); end

      sig do
        params(
          attempt_id: String,
          options: T.nilable(Options::GetPlatformAuthAttemptOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_auth_attempt_as_request(attempt_id, options = T.unsafe(nil)); end

      GET_PLATFORM_BRANDING_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          branding_id: String,
          options: T.nilable(Options::GetPlatformBrandingOptions)
        ).returns(Models::BrandingRevisionResponse)
      end
      def get_platform_branding(branding_id, options = T.unsafe(nil)); end

      sig do
        params(
          branding_id: String,
          options: T.nilable(Options::GetPlatformBrandingOptions)
        ).returns(::ZitadelClient::ApiResult[Models::BrandingRevisionResponse])
      end
      def get_platform_branding_with_http_info(branding_id, options = T.unsafe(nil)); end

      sig do
        params(
          branding_id: String,
          options: T.nilable(Options::GetPlatformBrandingOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_branding_with_streaming_response(branding_id, options = T.unsafe(nil)); end

      sig do
        params(
          branding_id: String,
          options: T.nilable(Options::GetPlatformBrandingOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_branding_as_request(branding_id, options = T.unsafe(nil)); end

      GET_PLATFORM_CONNECTION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          connection_id: String,
          options: T.nilable(Options::GetPlatformConnectionOptions)
        ).returns(Models::ConnectionResponse)
      end
      def get_platform_connection(connection_id, options = T.unsafe(nil)); end

      sig do
        params(
          connection_id: String,
          options: T.nilable(Options::GetPlatformConnectionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ConnectionResponse])
      end
      def get_platform_connection_with_http_info(connection_id, options = T.unsafe(nil)); end

      sig do
        params(
          connection_id: String,
          options: T.nilable(Options::GetPlatformConnectionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_connection_with_streaming_response(connection_id, options = T.unsafe(nil)); end

      sig do
        params(
          connection_id: String,
          options: T.nilable(Options::GetPlatformConnectionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_connection_as_request(connection_id, options = T.unsafe(nil)); end

      GET_PLATFORM_CONNECTION_REVISION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          revision_id: String,
          options: T.nilable(Options::GetPlatformConnectionRevisionOptions)
        ).returns(Models::ConnectionResponse)
      end
      def get_platform_connection_revision(revision_id, options = T.unsafe(nil)); end

      sig do
        params(
          revision_id: String,
          options: T.nilable(Options::GetPlatformConnectionRevisionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ConnectionResponse])
      end
      def get_platform_connection_revision_with_http_info(revision_id, options = T.unsafe(nil)); end

      sig do
        params(
          revision_id: String,
          options: T.nilable(Options::GetPlatformConnectionRevisionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_connection_revision_with_streaming_response(revision_id, options = T.unsafe(nil)); end

      sig do
        params(
          revision_id: String,
          options: T.nilable(Options::GetPlatformConnectionRevisionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_connection_revision_as_request(revision_id, options = T.unsafe(nil)); end

      GET_PLATFORM_DELEGATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          delegation_id: String,
          options: T.nilable(Options::GetPlatformDelegationOptions)
        ).returns(Models::Delegation)
      end
      def get_platform_delegation(delegation_id, options = T.unsafe(nil)); end

      sig do
        params(
          delegation_id: String,
          options: T.nilable(Options::GetPlatformDelegationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Delegation])
      end
      def get_platform_delegation_with_http_info(delegation_id, options = T.unsafe(nil)); end

      sig do
        params(
          delegation_id: String,
          options: T.nilable(Options::GetPlatformDelegationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_delegation_with_streaming_response(delegation_id, options = T.unsafe(nil)); end

      sig do
        params(
          delegation_id: String,
          options: T.nilable(Options::GetPlatformDelegationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_delegation_as_request(delegation_id, options = T.unsafe(nil)); end

      GET_PLATFORM_DEPLOYMENT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          deployment_id: String,
          options: T.nilable(Options::GetPlatformDeploymentOptions)
        ).returns(Models::Deployment)
      end
      def get_platform_deployment(deployment_id, options = T.unsafe(nil)); end

      sig do
        params(
          deployment_id: String,
          options: T.nilable(Options::GetPlatformDeploymentOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Deployment])
      end
      def get_platform_deployment_with_http_info(deployment_id, options = T.unsafe(nil)); end

      sig do
        params(
          deployment_id: String,
          options: T.nilable(Options::GetPlatformDeploymentOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_deployment_with_streaming_response(deployment_id, options = T.unsafe(nil)); end

      sig do
        params(
          deployment_id: String,
          options: T.nilable(Options::GetPlatformDeploymentOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_deployment_as_request(deployment_id, options = T.unsafe(nil)); end

      GET_PLATFORM_EVENT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(event_id: String, options: T.nilable(Options::GetPlatformEventOptions)).returns(Models::Event) }
      def get_platform_event(event_id, options = T.unsafe(nil)); end

      sig do
        params(
          event_id: String,
          options: T.nilable(Options::GetPlatformEventOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Event])
      end
      def get_platform_event_with_http_info(event_id, options = T.unsafe(nil)); end

      sig do
        params(
          event_id: String,
          options: T.nilable(Options::GetPlatformEventOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_event_with_streaming_response(event_id, options = T.unsafe(nil)); end

      sig do
        params(
          event_id: String,
          options: T.nilable(Options::GetPlatformEventOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_event_as_request(event_id, options = T.unsafe(nil)); end

      GET_PLATFORM_FLOW_DEFINITION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          flow_definition_id: String,
          options: T.nilable(Options::GetPlatformFlowDefinitionOptions)
        ).returns(Models::FlowDefinitionResponse)
      end
      def get_platform_flow_definition(flow_definition_id, options = T.unsafe(nil)); end

      sig do
        params(
          flow_definition_id: String,
          options: T.nilable(Options::GetPlatformFlowDefinitionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::FlowDefinitionResponse])
      end
      def get_platform_flow_definition_with_http_info(flow_definition_id, options = T.unsafe(nil)); end

      sig do
        params(
          flow_definition_id: String,
          options: T.nilable(Options::GetPlatformFlowDefinitionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_flow_definition_with_streaming_response(flow_definition_id, options = T.unsafe(nil)); end

      sig do
        params(
          flow_definition_id: String,
          options: T.nilable(Options::GetPlatformFlowDefinitionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_flow_definition_as_request(flow_definition_id, options = T.unsafe(nil)); end

      GET_PLATFORM_FLOW_STEP_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          flow_id: String,
          options: T.nilable(Options::GetPlatformFlowStepOptions)
        ).returns(Models::FlowResponse)
      end
      def get_platform_flow_step(flow_id, options = T.unsafe(nil)); end

      sig do
        params(
          flow_id: String,
          options: T.nilable(Options::GetPlatformFlowStepOptions)
        ).returns(::ZitadelClient::ApiResult[Models::FlowResponse])
      end
      def get_platform_flow_step_with_http_info(flow_id, options = T.unsafe(nil)); end

      sig do
        params(
          flow_id: String,
          options: T.nilable(Options::GetPlatformFlowStepOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_flow_step_with_streaming_response(flow_id, options = T.unsafe(nil)); end

      sig do
        params(
          flow_id: String,
          options: T.nilable(Options::GetPlatformFlowStepOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_flow_step_as_request(flow_id, options = T.unsafe(nil)); end

      GET_PLATFORM_O_AUTH_SETTINGS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          oauth_settings_id: String,
          options: T.nilable(Options::GetPlatformOAuthSettingsOptions)
        ).returns(Models::OauthSettingsRevisionResponse)
      end
      def get_platform_o_auth_settings(oauth_settings_id, options = T.unsafe(nil)); end

      sig do
        params(
          oauth_settings_id: String,
          options: T.nilable(Options::GetPlatformOAuthSettingsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::OauthSettingsRevisionResponse])
      end
      def get_platform_o_auth_settings_with_http_info(oauth_settings_id, options = T.unsafe(nil)); end

      sig do
        params(
          oauth_settings_id: String,
          options: T.nilable(Options::GetPlatformOAuthSettingsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_o_auth_settings_with_streaming_response(oauth_settings_id, options = T.unsafe(nil)); end

      sig do
        params(
          oauth_settings_id: String,
          options: T.nilable(Options::GetPlatformOAuthSettingsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_o_auth_settings_as_request(oauth_settings_id, options = T.unsafe(nil)); end

      GET_PLATFORM_POLICY_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(policy_id: String, options: T.nilable(Options::GetPlatformPolicyOptions)).returns(Models::Policy) }
      def get_platform_policy(policy_id, options = T.unsafe(nil)); end

      sig do
        params(
          policy_id: String,
          options: T.nilable(Options::GetPlatformPolicyOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Policy])
      end
      def get_platform_policy_with_http_info(policy_id, options = T.unsafe(nil)); end

      sig do
        params(
          policy_id: String,
          options: T.nilable(Options::GetPlatformPolicyOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_policy_with_streaming_response(policy_id, options = T.unsafe(nil)); end

      sig do
        params(
          policy_id: String,
          options: T.nilable(Options::GetPlatformPolicyOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_policy_as_request(policy_id, options = T.unsafe(nil)); end

      GET_PLATFORM_POLICY_REVISION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          revision_id: String,
          options: T.nilable(Options::GetPlatformPolicyRevisionOptions)
        ).returns(Models::Policy)
      end
      def get_platform_policy_revision(revision_id, options = T.unsafe(nil)); end

      sig do
        params(
          revision_id: String,
          options: T.nilable(Options::GetPlatformPolicyRevisionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Policy])
      end
      def get_platform_policy_revision_with_http_info(revision_id, options = T.unsafe(nil)); end

      sig do
        params(
          revision_id: String,
          options: T.nilable(Options::GetPlatformPolicyRevisionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_policy_revision_with_streaming_response(revision_id, options = T.unsafe(nil)); end

      sig do
        params(
          revision_id: String,
          options: T.nilable(Options::GetPlatformPolicyRevisionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_policy_revision_as_request(revision_id, options = T.unsafe(nil)); end

      GET_PLATFORM_RELEASE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          release_id: String,
          options: T.nilable(Options::GetPlatformReleaseOptions)
        ).returns(Models::Release)
      end
      def get_platform_release(release_id, options = T.unsafe(nil)); end

      sig do
        params(
          release_id: String,
          options: T.nilable(Options::GetPlatformReleaseOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Release])
      end
      def get_platform_release_with_http_info(release_id, options = T.unsafe(nil)); end

      sig do
        params(
          release_id: String,
          options: T.nilable(Options::GetPlatformReleaseOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_release_with_streaming_response(release_id, options = T.unsafe(nil)); end

      sig do
        params(
          release_id: String,
          options: T.nilable(Options::GetPlatformReleaseOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_release_as_request(release_id, options = T.unsafe(nil)); end

      GET_PLATFORM_SCHEMA_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(schema_id: String, options: T.nilable(Options::GetPlatformSchemaOptions)).returns(Models::Schema) }
      def get_platform_schema(schema_id, options = T.unsafe(nil)); end

      sig do
        params(
          schema_id: String,
          options: T.nilable(Options::GetPlatformSchemaOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Schema])
      end
      def get_platform_schema_with_http_info(schema_id, options = T.unsafe(nil)); end

      sig do
        params(
          schema_id: String,
          options: T.nilable(Options::GetPlatformSchemaOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_schema_with_streaming_response(schema_id, options = T.unsafe(nil)); end

      sig do
        params(
          schema_id: String,
          options: T.nilable(Options::GetPlatformSchemaOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_schema_as_request(schema_id, options = T.unsafe(nil)); end

      GET_PLATFORM_VARIABLE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          variable_name: String,
          options: T.nilable(Options::GetPlatformVariableOptions)
        ).returns(Models::VariableByKind)
      end
      def get_platform_variable(variable_name, options = T.unsafe(nil)); end

      sig do
        params(
          variable_name: String,
          options: T.nilable(Options::GetPlatformVariableOptions)
        ).returns(::ZitadelClient::ApiResult[Models::VariableByKind])
      end
      def get_platform_variable_with_http_info(variable_name, options = T.unsafe(nil)); end

      sig do
        params(
          variable_name: String,
          options: T.nilable(Options::GetPlatformVariableOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_variable_with_streaming_response(variable_name, options = T.unsafe(nil)); end

      sig do
        params(
          variable_name: String,
          options: T.nilable(Options::GetPlatformVariableOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_variable_as_request(variable_name, options = T.unsafe(nil)); end

      LIST_PLATFORM_ADMINS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::ListPlatformAdminsOptions)).returns(Models::ListPlatformAdminsResponse) }
      def list_platform_admins(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformAdminsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListPlatformAdminsResponse])
      end
      def list_platform_admins_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListPlatformAdminsOptions)).returns(::ZitadelClient::ByteStream) }
      def list_platform_admins_with_streaming_response(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListPlatformAdminsOptions)).returns(::ZitadelClient::BuiltRequest) }
      def list_platform_admins_as_request(options = T.unsafe(nil)); end

      LIST_PLATFORM_BRANDING_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::ListPlatformBrandingOptions)).returns(Models::ListBrandingResponse) }
      def list_platform_branding(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformBrandingOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListBrandingResponse])
      end
      def list_platform_branding_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListPlatformBrandingOptions)).returns(::ZitadelClient::ByteStream) }
      def list_platform_branding_with_streaming_response(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListPlatformBrandingOptions)).returns(::ZitadelClient::BuiltRequest) }
      def list_platform_branding_as_request(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformBrandingOptions)
        ).returns(::ZitadelClient::Paginator[Models::BrandingRevisionSummary, String])
      end
      def list_platform_branding_pages(options = T.unsafe(nil)); end

      LIST_PLATFORM_CONNECTION_REVISIONS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          connection_id: String,
          options: T.nilable(Options::ListPlatformConnectionRevisionsOptions)
        ).returns(Models::ListConnectionRevisionsResponse)
      end
      def list_platform_connection_revisions(connection_id, options = T.unsafe(nil)); end

      sig do
        params(
          connection_id: String,
          options: T.nilable(Options::ListPlatformConnectionRevisionsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListConnectionRevisionsResponse])
      end
      def list_platform_connection_revisions_with_http_info(connection_id, options = T.unsafe(nil)); end

      sig do
        params(
          connection_id: String,
          options: T.nilable(Options::ListPlatformConnectionRevisionsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_platform_connection_revisions_with_streaming_response(connection_id, options = T.unsafe(nil)); end

      sig do
        params(
          connection_id: String,
          options: T.nilable(Options::ListPlatformConnectionRevisionsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_platform_connection_revisions_as_request(connection_id, options = T.unsafe(nil)); end

      sig do
        params(
          connection_id: String,
          options: T.nilable(Options::ListPlatformConnectionRevisionsOptions)
        ).returns(::ZitadelClient::Paginator[Models::ConnectionResponse, String])
      end
      def list_platform_connection_revisions_pages(connection_id, options = T.unsafe(nil)); end

      LIST_PLATFORM_DEPLOYMENT_VARIABLES_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          deployment_id: String,
          options: T.nilable(Options::ListPlatformDeploymentVariablesOptions)
        ).returns(T::Hash[String, Models::Variable])
      end
      def list_platform_deployment_variables(deployment_id, options = T.unsafe(nil)); end

      sig do
        params(
          deployment_id: String,
          options: T.nilable(Options::ListPlatformDeploymentVariablesOptions)
        ).returns(::ZitadelClient::ApiResult[T::Hash[String, Models::Variable]])
      end
      def list_platform_deployment_variables_with_http_info(deployment_id, options = T.unsafe(nil)); end

      sig do
        params(
          deployment_id: String,
          options: T.nilable(Options::ListPlatformDeploymentVariablesOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_platform_deployment_variables_with_streaming_response(deployment_id, options = T.unsafe(nil)); end

      sig do
        params(
          deployment_id: String,
          options: T.nilable(Options::ListPlatformDeploymentVariablesOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_platform_deployment_variables_as_request(deployment_id, options = T.unsafe(nil)); end

      LIST_PLATFORM_DEPLOYMENTS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          options: T.nilable(Options::ListPlatformDeploymentsOptions)
        ).returns(Models::ListDeploymentsResponse)
      end
      def list_platform_deployments(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformDeploymentsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListDeploymentsResponse])
      end
      def list_platform_deployments_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListPlatformDeploymentsOptions)).returns(::ZitadelClient::ByteStream) }
      def list_platform_deployments_with_streaming_response(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListPlatformDeploymentsOptions)).returns(::ZitadelClient::BuiltRequest) }
      def list_platform_deployments_as_request(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformDeploymentsOptions)
        ).returns(::ZitadelClient::Paginator[Models::Deployment, String])
      end
      def list_platform_deployments_pages(options = T.unsafe(nil)); end

      LIST_PLATFORM_EVENTS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::ListPlatformEventsOptions)).returns(Models::ListEventsResponse) }
      def list_platform_events(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformEventsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListEventsResponse])
      end
      def list_platform_events_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListPlatformEventsOptions)).returns(::ZitadelClient::ByteStream) }
      def list_platform_events_with_streaming_response(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListPlatformEventsOptions)).returns(::ZitadelClient::BuiltRequest) }
      def list_platform_events_as_request(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformEventsOptions)
        ).returns(::ZitadelClient::Paginator[Models::Event, String])
      end
      def list_platform_events_pages(options = T.unsafe(nil)); end

      LIST_PLATFORM_FLOW_DEFINITIONS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          options: T.nilable(Options::ListPlatformFlowDefinitionsOptions)
        ).returns(Models::FlowDefinitionListResponse)
      end
      def list_platform_flow_definitions(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformFlowDefinitionsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::FlowDefinitionListResponse])
      end
      def list_platform_flow_definitions_with_http_info(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformFlowDefinitionsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_platform_flow_definitions_with_streaming_response(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformFlowDefinitionsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_platform_flow_definitions_as_request(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformFlowDefinitionsOptions)
        ).returns(::ZitadelClient::Paginator[Models::FlowDefinitionResponse, String])
      end
      def list_platform_flow_definitions_pages(options = T.unsafe(nil)); end

      LIST_PLATFORM_POLICIES_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::ListPlatformPoliciesOptions)).returns(Models::ListPoliciesResponse) }
      def list_platform_policies(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformPoliciesOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListPoliciesResponse])
      end
      def list_platform_policies_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListPlatformPoliciesOptions)).returns(::ZitadelClient::ByteStream) }
      def list_platform_policies_with_streaming_response(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListPlatformPoliciesOptions)).returns(::ZitadelClient::BuiltRequest) }
      def list_platform_policies_as_request(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformPoliciesOptions)
        ).returns(::ZitadelClient::Paginator[Models::Policy, String])
      end
      def list_platform_policies_pages(options = T.unsafe(nil)); end

      LIST_PLATFORM_POLICY_REVISIONS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          policy_id: String,
          options: T.nilable(Options::ListPlatformPolicyRevisionsOptions)
        ).returns(Models::ListPolicyRevisionsResponse)
      end
      def list_platform_policy_revisions(policy_id, options = T.unsafe(nil)); end

      sig do
        params(
          policy_id: String,
          options: T.nilable(Options::ListPlatformPolicyRevisionsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListPolicyRevisionsResponse])
      end
      def list_platform_policy_revisions_with_http_info(policy_id, options = T.unsafe(nil)); end

      sig do
        params(
          policy_id: String,
          options: T.nilable(Options::ListPlatformPolicyRevisionsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_platform_policy_revisions_with_streaming_response(policy_id, options = T.unsafe(nil)); end

      sig do
        params(
          policy_id: String,
          options: T.nilable(Options::ListPlatformPolicyRevisionsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_platform_policy_revisions_as_request(policy_id, options = T.unsafe(nil)); end

      sig do
        params(
          policy_id: String,
          options: T.nilable(Options::ListPlatformPolicyRevisionsOptions)
        ).returns(::ZitadelClient::Paginator[Models::Policy, String])
      end
      def list_platform_policy_revisions_pages(policy_id, options = T.unsafe(nil)); end

      LIST_PLATFORM_PREVIEWS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::ListPlatformPreviewsOptions)).returns(Models::ListPreviewsResponse) }
      def list_platform_previews(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformPreviewsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListPreviewsResponse])
      end
      def list_platform_previews_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListPlatformPreviewsOptions)).returns(::ZitadelClient::ByteStream) }
      def list_platform_previews_with_streaming_response(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListPlatformPreviewsOptions)).returns(::ZitadelClient::BuiltRequest) }
      def list_platform_previews_as_request(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformPreviewsOptions)
        ).returns(::ZitadelClient::Paginator[Models::Preview, String])
      end
      def list_platform_previews_pages(options = T.unsafe(nil)); end

      LIST_PLATFORM_RELEASES_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::ListPlatformReleasesOptions)).returns(Models::ListReleasesResponse) }
      def list_platform_releases(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformReleasesOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListReleasesResponse])
      end
      def list_platform_releases_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListPlatformReleasesOptions)).returns(::ZitadelClient::ByteStream) }
      def list_platform_releases_with_streaming_response(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListPlatformReleasesOptions)).returns(::ZitadelClient::BuiltRequest) }
      def list_platform_releases_as_request(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformReleasesOptions)
        ).returns(::ZitadelClient::Paginator[Models::ReleaseSummary, String])
      end
      def list_platform_releases_pages(options = T.unsafe(nil)); end

      LIST_PLATFORM_SCHEMAS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::ListPlatformSchemasOptions)).returns(Models::ListSchemasResponse) }
      def list_platform_schemas(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformSchemasOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListSchemasResponse])
      end
      def list_platform_schemas_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListPlatformSchemasOptions)).returns(::ZitadelClient::ByteStream) }
      def list_platform_schemas_with_streaming_response(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListPlatformSchemasOptions)).returns(::ZitadelClient::BuiltRequest) }
      def list_platform_schemas_as_request(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformSchemasOptions)
        ).returns(::ZitadelClient::Paginator[Models::Schema, String])
      end
      def list_platform_schemas_pages(options = T.unsafe(nil)); end

      LIST_PLATFORM_VARIABLES_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          options: T.nilable(Options::ListPlatformVariablesOptions)
        ).returns(T::Hash[String, Models::VariableByKind])
      end
      def list_platform_variables(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListPlatformVariablesOptions)
        ).returns(::ZitadelClient::ApiResult[T::Hash[String, Models::VariableByKind]])
      end
      def list_platform_variables_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListPlatformVariablesOptions)).returns(::ZitadelClient::ByteStream) }
      def list_platform_variables_with_streaming_response(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListPlatformVariablesOptions)).returns(::ZitadelClient::BuiltRequest) }
      def list_platform_variables_as_request(options = T.unsafe(nil)); end

      PUBLISH_PLATFORM_APPLICATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          create_application_request: Models::CreateApplicationRequest,
          options: T.nilable(Options::PublishPlatformApplicationOptions)
        ).returns(Models::CreateApplicationResponse)
      end
      def publish_platform_application(create_application_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_application_request: Models::CreateApplicationRequest,
          options: T.nilable(Options::PublishPlatformApplicationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::CreateApplicationResponse])
      end
      def publish_platform_application_with_http_info(create_application_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_application_request: Models::CreateApplicationRequest,
          options: T.nilable(Options::PublishPlatformApplicationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def publish_platform_application_with_streaming_response(create_application_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_application_request: Models::CreateApplicationRequest,
          options: T.nilable(Options::PublishPlatformApplicationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def publish_platform_application_as_request(create_application_request, options = T.unsafe(nil)); end

      PUBLISH_PLATFORM_BRANDING_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          branding: Models::Branding,
          options: T.nilable(Options::PublishPlatformBrandingOptions)
        ).returns(Models::BrandingRevisionResponse)
      end
      def publish_platform_branding(branding, options = T.unsafe(nil)); end

      sig do
        params(
          branding: Models::Branding,
          options: T.nilable(Options::PublishPlatformBrandingOptions)
        ).returns(::ZitadelClient::ApiResult[Models::BrandingRevisionResponse])
      end
      def publish_platform_branding_with_http_info(branding, options = T.unsafe(nil)); end

      sig do
        params(
          branding: Models::Branding,
          options: T.nilable(Options::PublishPlatformBrandingOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def publish_platform_branding_with_streaming_response(branding, options = T.unsafe(nil)); end

      sig do
        params(
          branding: Models::Branding,
          options: T.nilable(Options::PublishPlatformBrandingOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def publish_platform_branding_as_request(branding, options = T.unsafe(nil)); end

      PUBLISH_PLATFORM_CONNECTION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          publish_connection_request: Models::PublishConnectionRequest,
          options: T.nilable(Options::PublishPlatformConnectionOptions)
        ).returns(Models::ConnectionResponse)
      end
      def publish_platform_connection(publish_connection_request, options = T.unsafe(nil)); end

      sig do
        params(
          publish_connection_request: Models::PublishConnectionRequest,
          options: T.nilable(Options::PublishPlatformConnectionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ConnectionResponse])
      end
      def publish_platform_connection_with_http_info(publish_connection_request, options = T.unsafe(nil)); end

      sig do
        params(
          publish_connection_request: Models::PublishConnectionRequest,
          options: T.nilable(Options::PublishPlatformConnectionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def publish_platform_connection_with_streaming_response(publish_connection_request, options = T.unsafe(nil)); end

      sig do
        params(
          publish_connection_request: Models::PublishConnectionRequest,
          options: T.nilable(Options::PublishPlatformConnectionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def publish_platform_connection_as_request(publish_connection_request, options = T.unsafe(nil)); end

      PUBLISH_PLATFORM_FLOW_DEFINITION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          create_flow_definition_request: Models::CreateFlowDefinitionRequest,
          options: T.nilable(Options::PublishPlatformFlowDefinitionOptions)
        ).returns(Models::FlowDefinitionResponse)
      end
      def publish_platform_flow_definition(create_flow_definition_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_flow_definition_request: Models::CreateFlowDefinitionRequest,
          options: T.nilable(Options::PublishPlatformFlowDefinitionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::FlowDefinitionResponse])
      end
      def publish_platform_flow_definition_with_http_info(create_flow_definition_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_flow_definition_request: Models::CreateFlowDefinitionRequest,
          options: T.nilable(Options::PublishPlatformFlowDefinitionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def publish_platform_flow_definition_with_streaming_response(create_flow_definition_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_flow_definition_request: Models::CreateFlowDefinitionRequest,
          options: T.nilable(Options::PublishPlatformFlowDefinitionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def publish_platform_flow_definition_as_request(create_flow_definition_request, options = T.unsafe(nil)); end

      PUBLISH_PLATFORM_POLICY_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          publish_policy_request: Models::PublishPolicyRequest,
          options: T.nilable(Options::PublishPlatformPolicyOptions)
        ).returns(Models::Policy)
      end
      def publish_platform_policy(publish_policy_request, options = T.unsafe(nil)); end

      sig do
        params(
          publish_policy_request: Models::PublishPolicyRequest,
          options: T.nilable(Options::PublishPlatformPolicyOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Policy])
      end
      def publish_platform_policy_with_http_info(publish_policy_request, options = T.unsafe(nil)); end

      sig do
        params(
          publish_policy_request: Models::PublishPolicyRequest,
          options: T.nilable(Options::PublishPlatformPolicyOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def publish_platform_policy_with_streaming_response(publish_policy_request, options = T.unsafe(nil)); end

      sig do
        params(
          publish_policy_request: Models::PublishPolicyRequest,
          options: T.nilable(Options::PublishPlatformPolicyOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def publish_platform_policy_as_request(publish_policy_request, options = T.unsafe(nil)); end

      PUBLISH_PLATFORM_SCHEMA_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          publish_schema_request: Models::PublishSchemaRequest,
          options: T.nilable(Options::PublishPlatformSchemaOptions)
        ).returns(Models::Schema)
      end
      def publish_platform_schema(publish_schema_request, options = T.unsafe(nil)); end

      sig do
        params(
          publish_schema_request: Models::PublishSchemaRequest,
          options: T.nilable(Options::PublishPlatformSchemaOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Schema])
      end
      def publish_platform_schema_with_http_info(publish_schema_request, options = T.unsafe(nil)); end

      sig do
        params(
          publish_schema_request: Models::PublishSchemaRequest,
          options: T.nilable(Options::PublishPlatformSchemaOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def publish_platform_schema_with_streaming_response(publish_schema_request, options = T.unsafe(nil)); end

      sig do
        params(
          publish_schema_request: Models::PublishSchemaRequest,
          options: T.nilable(Options::PublishPlatformSchemaOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def publish_platform_schema_as_request(publish_schema_request, options = T.unsafe(nil)); end

      QUERY_PLATFORM_APPLICATIONS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          query_applications_request: Models::QueryApplicationsRequest,
          options: T.nilable(Options::QueryPlatformApplicationsOptions)
        ).returns(Models::QueryApplicationsResponse)
      end
      def query_platform_applications(query_applications_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_applications_request: Models::QueryApplicationsRequest,
          options: T.nilable(Options::QueryPlatformApplicationsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::QueryApplicationsResponse])
      end
      def query_platform_applications_with_http_info(query_applications_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_applications_request: Models::QueryApplicationsRequest,
          options: T.nilable(Options::QueryPlatformApplicationsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def query_platform_applications_with_streaming_response(query_applications_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_applications_request: Models::QueryApplicationsRequest,
          options: T.nilable(Options::QueryPlatformApplicationsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def query_platform_applications_as_request(query_applications_request, options = T.unsafe(nil)); end

      QUERY_PLATFORM_CONNECTIONS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          query_connections_request: Models::QueryConnectionsRequest,
          options: T.nilable(Options::QueryPlatformConnectionsOptions)
        ).returns(Models::QueryConnectionsResponse)
      end
      def query_platform_connections(query_connections_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_connections_request: Models::QueryConnectionsRequest,
          options: T.nilable(Options::QueryPlatformConnectionsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::QueryConnectionsResponse])
      end
      def query_platform_connections_with_http_info(query_connections_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_connections_request: Models::QueryConnectionsRequest,
          options: T.nilable(Options::QueryPlatformConnectionsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def query_platform_connections_with_streaming_response(query_connections_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_connections_request: Models::QueryConnectionsRequest,
          options: T.nilable(Options::QueryPlatformConnectionsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def query_platform_connections_as_request(query_connections_request, options = T.unsafe(nil)); end

      QUERY_PLATFORM_DELEGATIONS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          query_delegations_request: Models::QueryDelegationsRequest,
          options: T.nilable(Options::QueryPlatformDelegationsOptions)
        ).returns(Models::QueryDelegationsResponse)
      end
      def query_platform_delegations(query_delegations_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_delegations_request: Models::QueryDelegationsRequest,
          options: T.nilable(Options::QueryPlatformDelegationsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::QueryDelegationsResponse])
      end
      def query_platform_delegations_with_http_info(query_delegations_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_delegations_request: Models::QueryDelegationsRequest,
          options: T.nilable(Options::QueryPlatformDelegationsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def query_platform_delegations_with_streaming_response(query_delegations_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_delegations_request: Models::QueryDelegationsRequest,
          options: T.nilable(Options::QueryPlatformDelegationsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def query_platform_delegations_as_request(query_delegations_request, options = T.unsafe(nil)); end

      REMOVE_PLATFORM_ORIGIN_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          remove_project_origin_request: Models::RemoveProjectOriginRequest,
          options: T.nilable(Options::RemovePlatformOriginOptions)
        ).void
      end
      def remove_platform_origin(remove_project_origin_request, options = T.unsafe(nil)); end

      sig do
        params(
          remove_project_origin_request: Models::RemoveProjectOriginRequest,
          options: T.nilable(Options::RemovePlatformOriginOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def remove_platform_origin_with_http_info(remove_project_origin_request, options = T.unsafe(nil)); end

      sig do
        params(
          remove_project_origin_request: Models::RemoveProjectOriginRequest,
          options: T.nilable(Options::RemovePlatformOriginOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def remove_platform_origin_as_request(remove_project_origin_request, options = T.unsafe(nil)); end

      REMOVE_PLATFORM_PREVIEW_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          remove_preview_request: Models::RemovePreviewRequest,
          options: T.nilable(Options::RemovePlatformPreviewOptions)
        ).void
      end
      def remove_platform_preview(remove_preview_request, options = T.unsafe(nil)); end

      sig do
        params(
          remove_preview_request: Models::RemovePreviewRequest,
          options: T.nilable(Options::RemovePlatformPreviewOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def remove_platform_preview_with_http_info(remove_preview_request, options = T.unsafe(nil)); end

      sig do
        params(
          remove_preview_request: Models::RemovePreviewRequest,
          options: T.nilable(Options::RemovePlatformPreviewOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def remove_platform_preview_as_request(remove_preview_request, options = T.unsafe(nil)); end

      REVOKE_PLATFORM_DELEGATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          delegation_id: String,
          options: T.nilable(Options::RevokePlatformDelegationOptions)
        ).returns(Models::Delegation)
      end
      def revoke_platform_delegation(delegation_id, options = T.unsafe(nil)); end

      sig do
        params(
          delegation_id: String,
          options: T.nilable(Options::RevokePlatformDelegationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Delegation])
      end
      def revoke_platform_delegation_with_http_info(delegation_id, options = T.unsafe(nil)); end

      sig do
        params(
          delegation_id: String,
          options: T.nilable(Options::RevokePlatformDelegationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def revoke_platform_delegation_with_streaming_response(delegation_id, options = T.unsafe(nil)); end

      sig do
        params(
          delegation_id: String,
          options: T.nilable(Options::RevokePlatformDelegationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def revoke_platform_delegation_as_request(delegation_id, options = T.unsafe(nil)); end

      REVOKE_PLATFORM_RELEASE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          release_id: String,
          options: T.nilable(Options::RevokePlatformReleaseOptions)
        ).returns(Models::Release)
      end
      def revoke_platform_release(release_id, options = T.unsafe(nil)); end

      sig do
        params(
          release_id: String,
          options: T.nilable(Options::RevokePlatformReleaseOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Release])
      end
      def revoke_platform_release_with_http_info(release_id, options = T.unsafe(nil)); end

      sig do
        params(
          release_id: String,
          options: T.nilable(Options::RevokePlatformReleaseOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def revoke_platform_release_with_streaming_response(release_id, options = T.unsafe(nil)); end

      sig do
        params(
          release_id: String,
          options: T.nilable(Options::RevokePlatformReleaseOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def revoke_platform_release_as_request(release_id, options = T.unsafe(nil)); end

      ROLLBACK_PLATFORM_DEPLOYMENT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          deployment_id: String,
          rollback_deployment_request: T.nilable(Models::RollbackDeploymentRequest),
          options: T.nilable(Options::RollbackPlatformDeploymentOptions)
        ).returns(Models::Deployment)
      end
      def rollback_platform_deployment(deployment_id, rollback_deployment_request, options = T.unsafe(nil)); end

      sig do
        params(
          deployment_id: String,
          rollback_deployment_request: T.nilable(Models::RollbackDeploymentRequest),
          options: T.nilable(Options::RollbackPlatformDeploymentOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Deployment])
      end
      def rollback_platform_deployment_with_http_info(deployment_id, rollback_deployment_request, options = T.unsafe(nil)); end

      sig do
        params(
          deployment_id: String,
          rollback_deployment_request: T.nilable(Models::RollbackDeploymentRequest),
          options: T.nilable(Options::RollbackPlatformDeploymentOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def rollback_platform_deployment_with_streaming_response(deployment_id, rollback_deployment_request, options = T.unsafe(nil)); end

      sig do
        params(
          deployment_id: String,
          rollback_deployment_request: T.nilable(Models::RollbackDeploymentRequest),
          options: T.nilable(Options::RollbackPlatformDeploymentOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def rollback_platform_deployment_as_request(deployment_id, rollback_deployment_request, options = T.unsafe(nil)); end

      ROTATE_PLATFORM_APPLICATION_CLIENT_SECRET_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          application_id: String,
          rotate_client_secret_request: Models::RotateClientSecretRequest,
          options: T.nilable(Options::RotatePlatformApplicationClientSecretOptions)
        ).returns(Models::RotateClientSecretResponse)
      end
      def rotate_platform_application_client_secret(application_id, rotate_client_secret_request, options = T.unsafe(nil)); end

      sig do
        params(
          application_id: String,
          rotate_client_secret_request: Models::RotateClientSecretRequest,
          options: T.nilable(Options::RotatePlatformApplicationClientSecretOptions)
        ).returns(::ZitadelClient::ApiResult[Models::RotateClientSecretResponse])
      end
      def rotate_platform_application_client_secret_with_http_info(application_id, rotate_client_secret_request, options = T.unsafe(nil)); end

      sig do
        params(
          application_id: String,
          rotate_client_secret_request: Models::RotateClientSecretRequest,
          options: T.nilable(Options::RotatePlatformApplicationClientSecretOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def rotate_platform_application_client_secret_with_streaming_response(application_id, rotate_client_secret_request, options = T.unsafe(nil)); end

      sig do
        params(
          application_id: String,
          rotate_client_secret_request: Models::RotateClientSecretRequest,
          options: T.nilable(Options::RotatePlatformApplicationClientSecretOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def rotate_platform_application_client_secret_as_request(application_id, rotate_client_secret_request, options = T.unsafe(nil)); end

      SET_PLATFORM_VARIABLES_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          request_body_param: T::Hash[String, Models::VariableInput],
          options: T.nilable(Options::SetPlatformVariablesOptions)
        ).returns(T::Hash[String, Models::VariableByKind])
      end
      def set_platform_variables(request_body_param, options = T.unsafe(nil)); end

      sig do
        params(
          request_body_param: T::Hash[String, Models::VariableInput],
          options: T.nilable(Options::SetPlatformVariablesOptions)
        ).returns(::ZitadelClient::ApiResult[T::Hash[String, Models::VariableByKind]])
      end
      def set_platform_variables_with_http_info(request_body_param, options = T.unsafe(nil)); end

      sig do
        params(
          request_body_param: T::Hash[String, Models::VariableInput],
          options: T.nilable(Options::SetPlatformVariablesOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def set_platform_variables_with_streaming_response(request_body_param, options = T.unsafe(nil)); end

      sig do
        params(
          request_body_param: T::Hash[String, Models::VariableInput],
          options: T.nilable(Options::SetPlatformVariablesOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def set_platform_variables_as_request(request_body_param, options = T.unsafe(nil)); end

      SUBMIT_PLATFORM_FLOW_STEP_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          flow_id: String,
          flow_submit_request: Models::FlowSubmitRequest,
          options: T.nilable(Options::SubmitPlatformFlowStepOptions)
        ).returns(Models::FlowResponse)
      end
      def submit_platform_flow_step(flow_id, flow_submit_request, options = T.unsafe(nil)); end

      sig do
        params(
          flow_id: String,
          flow_submit_request: Models::FlowSubmitRequest,
          options: T.nilable(Options::SubmitPlatformFlowStepOptions)
        ).returns(::ZitadelClient::ApiResult[Models::FlowResponse])
      end
      def submit_platform_flow_step_with_http_info(flow_id, flow_submit_request, options = T.unsafe(nil)); end

      sig do
        params(
          flow_id: String,
          flow_submit_request: Models::FlowSubmitRequest,
          options: T.nilable(Options::SubmitPlatformFlowStepOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def submit_platform_flow_step_with_streaming_response(flow_id, flow_submit_request, options = T.unsafe(nil)); end

      sig do
        params(
          flow_id: String,
          flow_submit_request: Models::FlowSubmitRequest,
          options: T.nilable(Options::SubmitPlatformFlowStepOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def submit_platform_flow_step_as_request(flow_id, flow_submit_request, options = T.unsafe(nil)); end

      UPDATE_PLATFORM_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          patch_project_request: Models::PatchProjectRequest,
          options: T.nilable(Options::UpdatePlatformOptions)
        ).returns(Models::ProjectDetailResponse)
      end
      def update_platform(patch_project_request, options = T.unsafe(nil)); end

      sig do
        params(
          patch_project_request: Models::PatchProjectRequest,
          options: T.nilable(Options::UpdatePlatformOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ProjectDetailResponse])
      end
      def update_platform_with_http_info(patch_project_request, options = T.unsafe(nil)); end

      sig do
        params(
          patch_project_request: Models::PatchProjectRequest,
          options: T.nilable(Options::UpdatePlatformOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def update_platform_with_streaming_response(patch_project_request, options = T.unsafe(nil)); end

      sig do
        params(
          patch_project_request: Models::PatchProjectRequest,
          options: T.nilable(Options::UpdatePlatformOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def update_platform_as_request(patch_project_request, options = T.unsafe(nil)); end

      VERIFY_PLATFORM_AUTH_ATTEMPT_CHALLENGE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          attempt_id: String,
          challenge_id: String,
          verify_challenge_request: Models::VerifyChallengeRequest,
          options: T.nilable(Options::VerifyPlatformAuthAttemptChallengeOptions)
        ).returns(Models::AuthAttemptResponse)
      end
      def verify_platform_auth_attempt_challenge(attempt_id, challenge_id, verify_challenge_request, options = T.unsafe(nil)); end

      sig do
        params(
          attempt_id: String,
          challenge_id: String,
          verify_challenge_request: Models::VerifyChallengeRequest,
          options: T.nilable(Options::VerifyPlatformAuthAttemptChallengeOptions)
        ).returns(::ZitadelClient::ApiResult[Models::AuthAttemptResponse])
      end
      def verify_platform_auth_attempt_challenge_with_http_info(attempt_id, challenge_id, verify_challenge_request, options = T.unsafe(nil)); end

      sig do
        params(
          attempt_id: String,
          challenge_id: String,
          verify_challenge_request: Models::VerifyChallengeRequest,
          options: T.nilable(Options::VerifyPlatformAuthAttemptChallengeOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def verify_platform_auth_attempt_challenge_with_streaming_response(attempt_id, challenge_id, verify_challenge_request, options = T.unsafe(nil)); end

      sig do
        params(
          attempt_id: String,
          challenge_id: String,
          verify_challenge_request: Models::VerifyChallengeRequest,
          options: T.nilable(Options::VerifyPlatformAuthAttemptChallengeOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def verify_platform_auth_attempt_challenge_as_request(attempt_id, challenge_id, verify_challenge_request, options = T.unsafe(nil)); end
    end
  end
end
