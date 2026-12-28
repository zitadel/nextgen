# typed: true

module ZitadelClient
  module Api
    class AuthenticationAttemptsApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      CREATE_AUTH_ATTEMPT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          create_auth_attempt_request: Models::CreateAuthAttemptRequest,
          options: T.nilable(Options::CreateAuthAttemptOptions)
        ).returns(Models::AuthAttemptResponse)
      end
      def create_auth_attempt(project_id, create_auth_attempt_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_auth_attempt_request: Models::CreateAuthAttemptRequest,
          options: T.nilable(Options::CreateAuthAttemptOptions)
        ).returns(::ZitadelClient::ApiResult[Models::AuthAttemptResponse])
      end
      def create_auth_attempt_with_http_info(project_id, create_auth_attempt_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_auth_attempt_request: Models::CreateAuthAttemptRequest,
          options: T.nilable(Options::CreateAuthAttemptOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_auth_attempt_with_streaming_response(project_id, create_auth_attempt_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_auth_attempt_request: Models::CreateAuthAttemptRequest,
          options: T.nilable(Options::CreateAuthAttemptOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_auth_attempt_as_request(project_id, create_auth_attempt_request, options = T.unsafe(nil)); end

      CREATE_AUTH_ATTEMPT_CHALLENGE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          attempt_id: String,
          issue_challenge_request: Models::IssueChallengeRequest,
          options: T.nilable(Options::CreateAuthAttemptChallengeOptions)
        ).returns(Models::ChallengeResponse)
      end
      def create_auth_attempt_challenge(project_id, attempt_id, issue_challenge_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          attempt_id: String,
          issue_challenge_request: Models::IssueChallengeRequest,
          options: T.nilable(Options::CreateAuthAttemptChallengeOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ChallengeResponse])
      end
      def create_auth_attempt_challenge_with_http_info(project_id, attempt_id, issue_challenge_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          attempt_id: String,
          issue_challenge_request: Models::IssueChallengeRequest,
          options: T.nilable(Options::CreateAuthAttemptChallengeOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_auth_attempt_challenge_with_streaming_response(project_id, attempt_id, issue_challenge_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          attempt_id: String,
          issue_challenge_request: Models::IssueChallengeRequest,
          options: T.nilable(Options::CreateAuthAttemptChallengeOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_auth_attempt_challenge_as_request(project_id, attempt_id, issue_challenge_request, options = T.unsafe(nil)); end

      CREATE_AUTH_ATTEMPT_HANDOFF_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          attempt_id: String,
          options: T.nilable(Options::CreateAuthAttemptHandoffOptions)
        ).returns(Models::HandoffResponse)
      end
      def create_auth_attempt_handoff(project_id, attempt_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          attempt_id: String,
          options: T.nilable(Options::CreateAuthAttemptHandoffOptions)
        ).returns(::ZitadelClient::ApiResult[Models::HandoffResponse])
      end
      def create_auth_attempt_handoff_with_http_info(project_id, attempt_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          attempt_id: String,
          options: T.nilable(Options::CreateAuthAttemptHandoffOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_auth_attempt_handoff_with_streaming_response(project_id, attempt_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          attempt_id: String,
          options: T.nilable(Options::CreateAuthAttemptHandoffOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_auth_attempt_handoff_as_request(project_id, attempt_id, options = T.unsafe(nil)); end

      GET_AUTH_ATTEMPT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          attempt_id: String,
          options: T.nilable(Options::GetAuthAttemptOptions)
        ).returns(Models::AuthAttemptResponse)
      end
      def get_auth_attempt(project_id, attempt_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          attempt_id: String,
          options: T.nilable(Options::GetAuthAttemptOptions)
        ).returns(::ZitadelClient::ApiResult[Models::AuthAttemptResponse])
      end
      def get_auth_attempt_with_http_info(project_id, attempt_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          attempt_id: String,
          options: T.nilable(Options::GetAuthAttemptOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_auth_attempt_with_streaming_response(project_id, attempt_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          attempt_id: String,
          options: T.nilable(Options::GetAuthAttemptOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_auth_attempt_as_request(project_id, attempt_id, options = T.unsafe(nil)); end

      VERIFY_AUTH_ATTEMPT_CHALLENGE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          attempt_id: String,
          challenge_id: String,
          verify_challenge_request: Models::VerifyChallengeRequest,
          options: T.nilable(Options::VerifyAuthAttemptChallengeOptions)
        ).returns(Models::AuthAttemptResponse)
      end
      def verify_auth_attempt_challenge(project_id, attempt_id, challenge_id, verify_challenge_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          attempt_id: String,
          challenge_id: String,
          verify_challenge_request: Models::VerifyChallengeRequest,
          options: T.nilable(Options::VerifyAuthAttemptChallengeOptions)
        ).returns(::ZitadelClient::ApiResult[Models::AuthAttemptResponse])
      end
      def verify_auth_attempt_challenge_with_http_info(project_id, attempt_id, challenge_id, verify_challenge_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          attempt_id: String,
          challenge_id: String,
          verify_challenge_request: Models::VerifyChallengeRequest,
          options: T.nilable(Options::VerifyAuthAttemptChallengeOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def verify_auth_attempt_challenge_with_streaming_response(project_id, attempt_id, challenge_id, verify_challenge_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          attempt_id: String,
          challenge_id: String,
          verify_challenge_request: Models::VerifyChallengeRequest,
          options: T.nilable(Options::VerifyAuthAttemptChallengeOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def verify_auth_attempt_challenge_as_request(project_id, attempt_id, challenge_id, verify_challenge_request, options = T.unsafe(nil)); end
    end
  end
end
