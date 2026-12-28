# typed: true

module ZitadelClient
  module Api
    class SessionsApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      CREATE_SESSION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          create_session_request: Models::CreateSessionRequest,
          options: T.nilable(Options::CreateSessionOptions)
        ).returns(Models::SessionWithTokenResponse)
      end
      def create_session(project_id, create_session_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_session_request: Models::CreateSessionRequest,
          options: T.nilable(Options::CreateSessionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::SessionWithTokenResponse])
      end
      def create_session_with_http_info(project_id, create_session_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_session_request: Models::CreateSessionRequest,
          options: T.nilable(Options::CreateSessionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_session_with_streaming_response(project_id, create_session_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_session_request: Models::CreateSessionRequest,
          options: T.nilable(Options::CreateSessionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_session_as_request(project_id, create_session_request, options = T.unsafe(nil)); end

      EXCHANGE_HANDOFF_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          exchange_request: Models::ExchangeRequest,
          options: T.nilable(Options::ExchangeHandoffOptions)
        ).returns(Models::SessionWithTokenResponse)
      end
      def exchange_handoff(project_id, exchange_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          exchange_request: Models::ExchangeRequest,
          options: T.nilable(Options::ExchangeHandoffOptions)
        ).returns(::ZitadelClient::ApiResult[Models::SessionWithTokenResponse])
      end
      def exchange_handoff_with_http_info(project_id, exchange_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          exchange_request: Models::ExchangeRequest,
          options: T.nilable(Options::ExchangeHandoffOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def exchange_handoff_with_streaming_response(project_id, exchange_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          exchange_request: Models::ExchangeRequest,
          options: T.nilable(Options::ExchangeHandoffOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def exchange_handoff_as_request(project_id, exchange_request, options = T.unsafe(nil)); end

      GET_MY_SESSION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetMySessionOptions)
        ).returns(Models::SessionResponse)
      end
      def get_my_session(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetMySessionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::SessionResponse])
      end
      def get_my_session_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetMySessionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_my_session_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetMySessionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_my_session_as_request(project_id, options = T.unsafe(nil)); end

      GET_MY_SESSION_CSRF_TOKEN_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetMySessionCsrfTokenOptions)
        ).returns(Models::CsrfTokenResponse)
      end
      def get_my_session_csrf_token(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetMySessionCsrfTokenOptions)
        ).returns(::ZitadelClient::ApiResult[Models::CsrfTokenResponse])
      end
      def get_my_session_csrf_token_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetMySessionCsrfTokenOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_my_session_csrf_token_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetMySessionCsrfTokenOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_my_session_csrf_token_as_request(project_id, options = T.unsafe(nil)); end

      GET_SESSION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          session_id: String,
          options: T.nilable(Options::GetSessionOptions)
        ).returns(Models::SessionResponse)
      end
      def get_session(project_id, session_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          session_id: String,
          options: T.nilable(Options::GetSessionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::SessionResponse])
      end
      def get_session_with_http_info(project_id, session_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          session_id: String,
          options: T.nilable(Options::GetSessionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_session_with_streaming_response(project_id, session_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          session_id: String,
          options: T.nilable(Options::GetSessionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_session_as_request(project_id, session_id, options = T.unsafe(nil)); end

      QUERY_SESSIONS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          query_sessions_request: Models::QuerySessionsRequest,
          options: T.nilable(Options::QuerySessionsOptions)
        ).returns(Models::QuerySessionsResponse)
      end
      def query_sessions(project_id, query_sessions_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_sessions_request: Models::QuerySessionsRequest,
          options: T.nilable(Options::QuerySessionsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::QuerySessionsResponse])
      end
      def query_sessions_with_http_info(project_id, query_sessions_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_sessions_request: Models::QuerySessionsRequest,
          options: T.nilable(Options::QuerySessionsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def query_sessions_with_streaming_response(project_id, query_sessions_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_sessions_request: Models::QuerySessionsRequest,
          options: T.nilable(Options::QuerySessionsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def query_sessions_as_request(project_id, query_sessions_request, options = T.unsafe(nil)); end

      REVOKE_MY_SESSION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(project_id: String, options: T.nilable(Options::RevokeMySessionOptions)).void }
      def revoke_my_session(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::RevokeMySessionOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def revoke_my_session_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::RevokeMySessionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def revoke_my_session_as_request(project_id, options = T.unsafe(nil)); end

      REVOKE_SESSION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(project_id: String, session_id: String, options: T.nilable(Options::RevokeSessionOptions)).void }
      def revoke_session(project_id, session_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          session_id: String,
          options: T.nilable(Options::RevokeSessionOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def revoke_session_with_http_info(project_id, session_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          session_id: String,
          options: T.nilable(Options::RevokeSessionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def revoke_session_as_request(project_id, session_id, options = T.unsafe(nil)); end
    end
  end
end
