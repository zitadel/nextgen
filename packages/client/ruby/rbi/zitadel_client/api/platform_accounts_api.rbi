# typed: true

module ZitadelClient
  module Api
    class PlatformAccountsApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      COMPLETE_MY_PLATFORM_PASSKEY_REGISTRATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          registration_id: String,
          complete_my_passkey_registration_request: Models::CompleteMyPasskeyRegistrationRequest,
          options: T.nilable(Options::CompleteMyPlatformPasskeyRegistrationOptions)
        ).returns(Models::FinishUserPasskeyRegistrationResponse)
      end
      def complete_my_platform_passkey_registration(registration_id, complete_my_passkey_registration_request, options = T.unsafe(nil)); end

      sig do
        params(
          registration_id: String,
          complete_my_passkey_registration_request: Models::CompleteMyPasskeyRegistrationRequest,
          options: T.nilable(Options::CompleteMyPlatformPasskeyRegistrationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::FinishUserPasskeyRegistrationResponse])
      end
      def complete_my_platform_passkey_registration_with_http_info(registration_id, complete_my_passkey_registration_request, options = T.unsafe(nil)); end

      sig do
        params(
          registration_id: String,
          complete_my_passkey_registration_request: Models::CompleteMyPasskeyRegistrationRequest,
          options: T.nilable(Options::CompleteMyPlatformPasskeyRegistrationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def complete_my_platform_passkey_registration_with_streaming_response(registration_id, complete_my_passkey_registration_request, options = T.unsafe(nil)); end

      sig do
        params(
          registration_id: String,
          complete_my_passkey_registration_request: Models::CompleteMyPasskeyRegistrationRequest,
          options: T.nilable(Options::CompleteMyPlatformPasskeyRegistrationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def complete_my_platform_passkey_registration_as_request(registration_id, complete_my_passkey_registration_request, options = T.unsafe(nil)); end

      COMPLETE_PLATFORM_USER_PASSKEY_REGISTRATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          user_id: String,
          registration_id: String,
          finish_user_passkey_registration_request: Models::FinishUserPasskeyRegistrationRequest,
          options: T.nilable(Options::CompletePlatformUserPasskeyRegistrationOptions)
        ).returns(Models::FinishUserPasskeyRegistrationResponse)
      end
      def complete_platform_user_passkey_registration(user_id, registration_id, finish_user_passkey_registration_request, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          registration_id: String,
          finish_user_passkey_registration_request: Models::FinishUserPasskeyRegistrationRequest,
          options: T.nilable(Options::CompletePlatformUserPasskeyRegistrationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::FinishUserPasskeyRegistrationResponse])
      end
      def complete_platform_user_passkey_registration_with_http_info(user_id, registration_id, finish_user_passkey_registration_request, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          registration_id: String,
          finish_user_passkey_registration_request: Models::FinishUserPasskeyRegistrationRequest,
          options: T.nilable(Options::CompletePlatformUserPasskeyRegistrationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def complete_platform_user_passkey_registration_with_streaming_response(user_id, registration_id, finish_user_passkey_registration_request, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          registration_id: String,
          finish_user_passkey_registration_request: Models::FinishUserPasskeyRegistrationRequest,
          options: T.nilable(Options::CompletePlatformUserPasskeyRegistrationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def complete_platform_user_passkey_registration_as_request(user_id, registration_id, finish_user_passkey_registration_request, options = T.unsafe(nil)); end

      CREATE_MY_PLATFORM_PASSKEY_REGISTRATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          create_my_passkey_registration_request: Models::CreateMyPasskeyRegistrationRequest,
          options: Options::CreateMyPlatformPasskeyRegistrationOptions
        ).returns(Models::CreateMyPasskeyRegistrationResponse)
      end
      def create_my_platform_passkey_registration(create_my_passkey_registration_request, options); end

      sig do
        params(
          create_my_passkey_registration_request: Models::CreateMyPasskeyRegistrationRequest,
          options: Options::CreateMyPlatformPasskeyRegistrationOptions
        ).returns(::ZitadelClient::ApiResult[Models::CreateMyPasskeyRegistrationResponse])
      end
      def create_my_platform_passkey_registration_with_http_info(create_my_passkey_registration_request, options); end

      sig do
        params(
          create_my_passkey_registration_request: Models::CreateMyPasskeyRegistrationRequest,
          options: Options::CreateMyPlatformPasskeyRegistrationOptions
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_my_platform_passkey_registration_with_streaming_response(create_my_passkey_registration_request, options); end

      sig do
        params(
          create_my_passkey_registration_request: Models::CreateMyPasskeyRegistrationRequest,
          options: Options::CreateMyPlatformPasskeyRegistrationOptions
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_my_platform_passkey_registration_as_request(create_my_passkey_registration_request, options); end

      CREATE_PLATFORM_SESSION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          create_session_request: Models::CreateSessionRequest,
          options: T.nilable(Options::CreatePlatformSessionOptions)
        ).returns(Models::SessionWithTokenResponse)
      end
      def create_platform_session(create_session_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_session_request: Models::CreateSessionRequest,
          options: T.nilable(Options::CreatePlatformSessionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::SessionWithTokenResponse])
      end
      def create_platform_session_with_http_info(create_session_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_session_request: Models::CreateSessionRequest,
          options: T.nilable(Options::CreatePlatformSessionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_platform_session_with_streaming_response(create_session_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_session_request: Models::CreateSessionRequest,
          options: T.nilable(Options::CreatePlatformSessionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_platform_session_as_request(create_session_request, options = T.unsafe(nil)); end

      CREATE_PLATFORM_TEAM_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          create_team_request: Models::CreateTeamRequest,
          options: T.nilable(Options::CreatePlatformTeamOptions)
        ).returns(Models::TeamResponse)
      end
      def create_platform_team(create_team_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_team_request: Models::CreateTeamRequest,
          options: T.nilable(Options::CreatePlatformTeamOptions)
        ).returns(::ZitadelClient::ApiResult[Models::TeamResponse])
      end
      def create_platform_team_with_http_info(create_team_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_team_request: Models::CreateTeamRequest,
          options: T.nilable(Options::CreatePlatformTeamOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_platform_team_with_streaming_response(create_team_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_team_request: Models::CreateTeamRequest,
          options: T.nilable(Options::CreatePlatformTeamOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_platform_team_as_request(create_team_request, options = T.unsafe(nil)); end

      CREATE_PLATFORM_TEAM_MEMBERSHIP_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          team_id: String,
          create_team_membership_request: Models::CreateTeamMembershipRequest,
          options: T.nilable(Options::CreatePlatformTeamMembershipOptions)
        ).returns(Models::TeamMembership)
      end
      def create_platform_team_membership(team_id, create_team_membership_request, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          create_team_membership_request: Models::CreateTeamMembershipRequest,
          options: T.nilable(Options::CreatePlatformTeamMembershipOptions)
        ).returns(::ZitadelClient::ApiResult[Models::TeamMembership])
      end
      def create_platform_team_membership_with_http_info(team_id, create_team_membership_request, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          create_team_membership_request: Models::CreateTeamMembershipRequest,
          options: T.nilable(Options::CreatePlatformTeamMembershipOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_platform_team_membership_with_streaming_response(team_id, create_team_membership_request, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          create_team_membership_request: Models::CreateTeamMembershipRequest,
          options: T.nilable(Options::CreatePlatformTeamMembershipOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_platform_team_membership_as_request(team_id, create_team_membership_request, options = T.unsafe(nil)); end

      CREATE_PLATFORM_USER_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          create_user_request: Models::CreateUserRequest,
          options: T.nilable(Options::CreatePlatformUserOptions)
        ).returns(Models::User)
      end
      def create_platform_user(create_user_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_user_request: Models::CreateUserRequest,
          options: T.nilable(Options::CreatePlatformUserOptions)
        ).returns(::ZitadelClient::ApiResult[Models::User])
      end
      def create_platform_user_with_http_info(create_user_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_user_request: Models::CreateUserRequest,
          options: T.nilable(Options::CreatePlatformUserOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_platform_user_with_streaming_response(create_user_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_user_request: Models::CreateUserRequest,
          options: T.nilable(Options::CreatePlatformUserOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_platform_user_as_request(create_user_request, options = T.unsafe(nil)); end

      CREATE_PLATFORM_USER_PASSKEY_REGISTRATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          user_id: String,
          begin_user_passkey_registration_request: Models::BeginUserPasskeyRegistrationRequest,
          options: T.nilable(Options::CreatePlatformUserPasskeyRegistrationOptions)
        ).returns(Models::BeginUserPasskeyRegistrationResponse)
      end
      def create_platform_user_passkey_registration(user_id, begin_user_passkey_registration_request, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          begin_user_passkey_registration_request: Models::BeginUserPasskeyRegistrationRequest,
          options: T.nilable(Options::CreatePlatformUserPasskeyRegistrationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::BeginUserPasskeyRegistrationResponse])
      end
      def create_platform_user_passkey_registration_with_http_info(user_id, begin_user_passkey_registration_request, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          begin_user_passkey_registration_request: Models::BeginUserPasskeyRegistrationRequest,
          options: T.nilable(Options::CreatePlatformUserPasskeyRegistrationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_platform_user_passkey_registration_with_streaming_response(user_id, begin_user_passkey_registration_request, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          begin_user_passkey_registration_request: Models::BeginUserPasskeyRegistrationRequest,
          options: T.nilable(Options::CreatePlatformUserPasskeyRegistrationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_platform_user_passkey_registration_as_request(user_id, begin_user_passkey_registration_request, options = T.unsafe(nil)); end

      DEACTIVATE_PLATFORM_TEAM_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(team_id: String, options: T.nilable(Options::DeactivatePlatformTeamOptions)).void }
      def deactivate_platform_team(team_id, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          options: T.nilable(Options::DeactivatePlatformTeamOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def deactivate_platform_team_with_http_info(team_id, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          options: T.nilable(Options::DeactivatePlatformTeamOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def deactivate_platform_team_as_request(team_id, options = T.unsafe(nil)); end

      DELETE_MY_PLATFORM_IDENTITY_LINK_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(identity_link_id: String, options: T.nilable(Options::DeleteMyPlatformIdentityLinkOptions)).void }
      def delete_my_platform_identity_link(identity_link_id, options = T.unsafe(nil)); end

      sig do
        params(
          identity_link_id: String,
          options: T.nilable(Options::DeleteMyPlatformIdentityLinkOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def delete_my_platform_identity_link_with_http_info(identity_link_id, options = T.unsafe(nil)); end

      sig do
        params(
          identity_link_id: String,
          options: T.nilable(Options::DeleteMyPlatformIdentityLinkOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def delete_my_platform_identity_link_as_request(identity_link_id, options = T.unsafe(nil)); end

      DELETE_MY_PLATFORM_PASSKEY_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(passkey_id: String, options: T.nilable(Options::DeleteMyPlatformPasskeyOptions)).void }
      def delete_my_platform_passkey(passkey_id, options = T.unsafe(nil)); end

      sig do
        params(
          passkey_id: String,
          options: T.nilable(Options::DeleteMyPlatformPasskeyOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def delete_my_platform_passkey_with_http_info(passkey_id, options = T.unsafe(nil)); end

      sig do
        params(
          passkey_id: String,
          options: T.nilable(Options::DeleteMyPlatformPasskeyOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def delete_my_platform_passkey_as_request(passkey_id, options = T.unsafe(nil)); end

      DELETE_PLATFORM_TEAM_MEMBERSHIP_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          team_id: String,
          user_id: String,
          options: T.nilable(Options::DeletePlatformTeamMembershipOptions)
        ).void
      end
      def delete_platform_team_membership(team_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          user_id: String,
          options: T.nilable(Options::DeletePlatformTeamMembershipOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def delete_platform_team_membership_with_http_info(team_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          user_id: String,
          options: T.nilable(Options::DeletePlatformTeamMembershipOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def delete_platform_team_membership_as_request(team_id, user_id, options = T.unsafe(nil)); end

      DELETE_PLATFORM_TEAM_ROLE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(team_id: String, user_id: String, options: T.nilable(Options::DeletePlatformTeamRoleOptions)).void }
      def delete_platform_team_role(team_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          user_id: String,
          options: T.nilable(Options::DeletePlatformTeamRoleOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def delete_platform_team_role_with_http_info(team_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          user_id: String,
          options: T.nilable(Options::DeletePlatformTeamRoleOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def delete_platform_team_role_as_request(team_id, user_id, options = T.unsafe(nil)); end

      DELETE_PLATFORM_USER_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(user_id: String, options: T.nilable(Options::DeletePlatformUserOptions)).void }
      def delete_platform_user(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::DeletePlatformUserOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def delete_platform_user_with_http_info(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::DeletePlatformUserOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def delete_platform_user_as_request(user_id, options = T.unsafe(nil)); end

      DELETE_PLATFORM_USER_PASSKEY_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          user_id: String,
          passkey_id: String,
          options: T.nilable(Options::DeletePlatformUserPasskeyOptions)
        ).void
      end
      def delete_platform_user_passkey(user_id, passkey_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          passkey_id: String,
          options: T.nilable(Options::DeletePlatformUserPasskeyOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def delete_platform_user_passkey_with_http_info(user_id, passkey_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          passkey_id: String,
          options: T.nilable(Options::DeletePlatformUserPasskeyOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def delete_platform_user_passkey_as_request(user_id, passkey_id, options = T.unsafe(nil)); end

      EXCHANGE_PLATFORM_HANDOFF_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          exchange_request: Models::ExchangeRequest,
          options: T.nilable(Options::ExchangePlatformHandoffOptions)
        ).returns(Models::SessionWithTokenResponse)
      end
      def exchange_platform_handoff(exchange_request, options = T.unsafe(nil)); end

      sig do
        params(
          exchange_request: Models::ExchangeRequest,
          options: T.nilable(Options::ExchangePlatformHandoffOptions)
        ).returns(::ZitadelClient::ApiResult[Models::SessionWithTokenResponse])
      end
      def exchange_platform_handoff_with_http_info(exchange_request, options = T.unsafe(nil)); end

      sig do
        params(
          exchange_request: Models::ExchangeRequest,
          options: T.nilable(Options::ExchangePlatformHandoffOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def exchange_platform_handoff_with_streaming_response(exchange_request, options = T.unsafe(nil)); end

      sig do
        params(
          exchange_request: Models::ExchangeRequest,
          options: T.nilable(Options::ExchangePlatformHandoffOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def exchange_platform_handoff_as_request(exchange_request, options = T.unsafe(nil)); end

      GET_MY_PLATFORM_PASSWORD_STATE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::GetMyPlatformPasswordStateOptions)).returns(Models::UserPasswordState) }
      def get_my_platform_password_state(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::GetMyPlatformPasswordStateOptions)
        ).returns(::ZitadelClient::ApiResult[Models::UserPasswordState])
      end
      def get_my_platform_password_state_with_http_info(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::GetMyPlatformPasswordStateOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_my_platform_password_state_with_streaming_response(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::GetMyPlatformPasswordStateOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_my_platform_password_state_as_request(options = T.unsafe(nil)); end

      GET_MY_PLATFORM_SESSION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::GetMyPlatformSessionOptions)).returns(Models::SessionResponse) }
      def get_my_platform_session(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::GetMyPlatformSessionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::SessionResponse])
      end
      def get_my_platform_session_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::GetMyPlatformSessionOptions)).returns(::ZitadelClient::ByteStream) }
      def get_my_platform_session_with_streaming_response(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::GetMyPlatformSessionOptions)).returns(::ZitadelClient::BuiltRequest) }
      def get_my_platform_session_as_request(options = T.unsafe(nil)); end

      GET_MY_PLATFORM_SESSION_CSRF_TOKEN_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          options: T.nilable(Options::GetMyPlatformSessionCsrfTokenOptions)
        ).returns(Models::CsrfTokenResponse)
      end
      def get_my_platform_session_csrf_token(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::GetMyPlatformSessionCsrfTokenOptions)
        ).returns(::ZitadelClient::ApiResult[Models::CsrfTokenResponse])
      end
      def get_my_platform_session_csrf_token_with_http_info(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::GetMyPlatformSessionCsrfTokenOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_my_platform_session_csrf_token_with_streaming_response(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::GetMyPlatformSessionCsrfTokenOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_my_platform_session_csrf_token_as_request(options = T.unsafe(nil)); end

      GET_MY_PLATFORM_USER_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::GetMyPlatformUserOptions)).returns(Models::User) }
      def get_my_platform_user(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::GetMyPlatformUserOptions)
        ).returns(::ZitadelClient::ApiResult[Models::User])
      end
      def get_my_platform_user_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::GetMyPlatformUserOptions)).returns(::ZitadelClient::ByteStream) }
      def get_my_platform_user_with_streaming_response(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::GetMyPlatformUserOptions)).returns(::ZitadelClient::BuiltRequest) }
      def get_my_platform_user_as_request(options = T.unsafe(nil)); end

      GET_MY_PLATFORM_USER_SCHEMA_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::GetMyPlatformUserSchemaOptions)).returns(Models::Schema) }
      def get_my_platform_user_schema(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::GetMyPlatformUserSchemaOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Schema])
      end
      def get_my_platform_user_schema_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::GetMyPlatformUserSchemaOptions)).returns(::ZitadelClient::ByteStream) }
      def get_my_platform_user_schema_with_streaming_response(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::GetMyPlatformUserSchemaOptions)).returns(::ZitadelClient::BuiltRequest) }
      def get_my_platform_user_schema_as_request(options = T.unsafe(nil)); end

      GET_PLATFORM_SESSION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          session_id: String,
          options: T.nilable(Options::GetPlatformSessionOptions)
        ).returns(Models::SessionResponse)
      end
      def get_platform_session(session_id, options = T.unsafe(nil)); end

      sig do
        params(
          session_id: String,
          options: T.nilable(Options::GetPlatformSessionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::SessionResponse])
      end
      def get_platform_session_with_http_info(session_id, options = T.unsafe(nil)); end

      sig do
        params(
          session_id: String,
          options: T.nilable(Options::GetPlatformSessionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_session_with_streaming_response(session_id, options = T.unsafe(nil)); end

      sig do
        params(
          session_id: String,
          options: T.nilable(Options::GetPlatformSessionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_session_as_request(session_id, options = T.unsafe(nil)); end

      GET_PLATFORM_TEAM_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(team_id: String, options: T.nilable(Options::GetPlatformTeamOptions)).returns(Models::TeamResponse) }
      def get_platform_team(team_id, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          options: T.nilable(Options::GetPlatformTeamOptions)
        ).returns(::ZitadelClient::ApiResult[Models::TeamResponse])
      end
      def get_platform_team_with_http_info(team_id, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          options: T.nilable(Options::GetPlatformTeamOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_team_with_streaming_response(team_id, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          options: T.nilable(Options::GetPlatformTeamOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_team_as_request(team_id, options = T.unsafe(nil)); end

      GET_PLATFORM_TEAM_ROLE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          team_id: String,
          user_id: String,
          options: T.nilable(Options::GetPlatformTeamRoleOptions)
        ).returns(Models::TeamRole)
      end
      def get_platform_team_role(team_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          user_id: String,
          options: T.nilable(Options::GetPlatformTeamRoleOptions)
        ).returns(::ZitadelClient::ApiResult[Models::TeamRole])
      end
      def get_platform_team_role_with_http_info(team_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          user_id: String,
          options: T.nilable(Options::GetPlatformTeamRoleOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_team_role_with_streaming_response(team_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          user_id: String,
          options: T.nilable(Options::GetPlatformTeamRoleOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_team_role_as_request(team_id, user_id, options = T.unsafe(nil)); end

      GET_PLATFORM_USER_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(user_id: String, options: T.nilable(Options::GetPlatformUserOptions)).returns(Models::User) }
      def get_platform_user(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::GetPlatformUserOptions)
        ).returns(::ZitadelClient::ApiResult[Models::User])
      end
      def get_platform_user_with_http_info(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::GetPlatformUserOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_user_with_streaming_response(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::GetPlatformUserOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_user_as_request(user_id, options = T.unsafe(nil)); end

      GET_PLATFORM_USER_PASSWORD_STATE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::GetPlatformUserPasswordStateOptions)
        ).returns(Models::UserPasswordState)
      end
      def get_platform_user_password_state(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::GetPlatformUserPasswordStateOptions)
        ).returns(::ZitadelClient::ApiResult[Models::UserPasswordState])
      end
      def get_platform_user_password_state_with_http_info(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::GetPlatformUserPasswordStateOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_platform_user_password_state_with_streaming_response(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::GetPlatformUserPasswordStateOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_platform_user_password_state_as_request(user_id, options = T.unsafe(nil)); end

      LIST_MY_PLATFORM_CONSENTS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::ListMyPlatformConsentsOptions)).returns(Models::ListMyConsentsResponse) }
      def list_my_platform_consents(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListMyPlatformConsentsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListMyConsentsResponse])
      end
      def list_my_platform_consents_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListMyPlatformConsentsOptions)).returns(::ZitadelClient::ByteStream) }
      def list_my_platform_consents_with_streaming_response(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListMyPlatformConsentsOptions)).returns(::ZitadelClient::BuiltRequest) }
      def list_my_platform_consents_as_request(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListMyPlatformConsentsOptions)
        ).returns(::ZitadelClient::Paginator[Models::Consent, String])
      end
      def list_my_platform_consents_pages(options = T.unsafe(nil)); end

      LIST_MY_PLATFORM_IDENTITY_LINKS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          options: T.nilable(Options::ListMyPlatformIdentityLinksOptions)
        ).returns(Models::ListUserIdentityLinksResponse)
      end
      def list_my_platform_identity_links(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListMyPlatformIdentityLinksOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListUserIdentityLinksResponse])
      end
      def list_my_platform_identity_links_with_http_info(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListMyPlatformIdentityLinksOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_my_platform_identity_links_with_streaming_response(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListMyPlatformIdentityLinksOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_my_platform_identity_links_as_request(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListMyPlatformIdentityLinksOptions)
        ).returns(::ZitadelClient::Paginator[Models::UserIdentityLink, String])
      end
      def list_my_platform_identity_links_pages(options = T.unsafe(nil)); end

      LIST_MY_PLATFORM_PASSKEYS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          options: T.nilable(Options::ListMyPlatformPasskeysOptions)
        ).returns(Models::ListUserPasskeysResponse)
      end
      def list_my_platform_passkeys(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListMyPlatformPasskeysOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListUserPasskeysResponse])
      end
      def list_my_platform_passkeys_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListMyPlatformPasskeysOptions)).returns(::ZitadelClient::ByteStream) }
      def list_my_platform_passkeys_with_streaming_response(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListMyPlatformPasskeysOptions)).returns(::ZitadelClient::BuiltRequest) }
      def list_my_platform_passkeys_as_request(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListMyPlatformPasskeysOptions)
        ).returns(::ZitadelClient::Paginator[Models::UserPasskey, String])
      end
      def list_my_platform_passkeys_pages(options = T.unsafe(nil)); end

      LIST_MY_PLATFORM_SESSIONS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::ListMyPlatformSessionsOptions)).returns(Models::QuerySessionsResponse) }
      def list_my_platform_sessions(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListMyPlatformSessionsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::QuerySessionsResponse])
      end
      def list_my_platform_sessions_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListMyPlatformSessionsOptions)).returns(::ZitadelClient::ByteStream) }
      def list_my_platform_sessions_with_streaming_response(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListMyPlatformSessionsOptions)).returns(::ZitadelClient::BuiltRequest) }
      def list_my_platform_sessions_as_request(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListMyPlatformSessionsOptions)
        ).returns(::ZitadelClient::Paginator[Models::SessionResponse, String])
      end
      def list_my_platform_sessions_pages(options = T.unsafe(nil)); end

      LIST_MY_PLATFORM_TEAMS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::ListMyPlatformTeamsOptions)).returns(Models::ListUserTeamsResponse) }
      def list_my_platform_teams(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListMyPlatformTeamsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListUserTeamsResponse])
      end
      def list_my_platform_teams_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListMyPlatformTeamsOptions)).returns(::ZitadelClient::ByteStream) }
      def list_my_platform_teams_with_streaming_response(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::ListMyPlatformTeamsOptions)).returns(::ZitadelClient::BuiltRequest) }
      def list_my_platform_teams_as_request(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListMyPlatformTeamsOptions)
        ).returns(::ZitadelClient::Paginator[Models::UserTeam, String])
      end
      def list_my_platform_teams_pages(options = T.unsafe(nil)); end

      LIST_PLATFORM_USER_IDENTITY_LINKS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::ListPlatformUserIdentityLinksOptions)
        ).returns(Models::ListUserIdentityLinksResponse)
      end
      def list_platform_user_identity_links(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::ListPlatformUserIdentityLinksOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListUserIdentityLinksResponse])
      end
      def list_platform_user_identity_links_with_http_info(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::ListPlatformUserIdentityLinksOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_platform_user_identity_links_with_streaming_response(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::ListPlatformUserIdentityLinksOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_platform_user_identity_links_as_request(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::ListPlatformUserIdentityLinksOptions)
        ).returns(::ZitadelClient::Paginator[Models::UserIdentityLink, String])
      end
      def list_platform_user_identity_links_pages(user_id, options = T.unsafe(nil)); end

      LIST_PLATFORM_USER_PASSKEYS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::ListPlatformUserPasskeysOptions)
        ).returns(Models::ListUserPasskeysResponse)
      end
      def list_platform_user_passkeys(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::ListPlatformUserPasskeysOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListUserPasskeysResponse])
      end
      def list_platform_user_passkeys_with_http_info(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::ListPlatformUserPasskeysOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_platform_user_passkeys_with_streaming_response(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::ListPlatformUserPasskeysOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_platform_user_passkeys_as_request(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::ListPlatformUserPasskeysOptions)
        ).returns(::ZitadelClient::Paginator[Models::UserPasskey, String])
      end
      def list_platform_user_passkeys_pages(user_id, options = T.unsafe(nil)); end

      LIST_PLATFORM_USER_TEAMS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::ListPlatformUserTeamsOptions)
        ).returns(Models::ListUserTeamsResponse)
      end
      def list_platform_user_teams(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::ListPlatformUserTeamsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListUserTeamsResponse])
      end
      def list_platform_user_teams_with_http_info(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::ListPlatformUserTeamsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_platform_user_teams_with_streaming_response(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::ListPlatformUserTeamsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_platform_user_teams_as_request(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::ListPlatformUserTeamsOptions)
        ).returns(::ZitadelClient::Paginator[Models::UserTeam, String])
      end
      def list_platform_user_teams_pages(user_id, options = T.unsafe(nil)); end

      QUERY_PLATFORM_SESSIONS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          query_sessions_request: Models::QuerySessionsRequest,
          options: T.nilable(Options::QueryPlatformSessionsOptions)
        ).returns(Models::QuerySessionsResponse)
      end
      def query_platform_sessions(query_sessions_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_sessions_request: Models::QuerySessionsRequest,
          options: T.nilable(Options::QueryPlatformSessionsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::QuerySessionsResponse])
      end
      def query_platform_sessions_with_http_info(query_sessions_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_sessions_request: Models::QuerySessionsRequest,
          options: T.nilable(Options::QueryPlatformSessionsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def query_platform_sessions_with_streaming_response(query_sessions_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_sessions_request: Models::QuerySessionsRequest,
          options: T.nilable(Options::QueryPlatformSessionsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def query_platform_sessions_as_request(query_sessions_request, options = T.unsafe(nil)); end

      QUERY_PLATFORM_TEAMS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          query_teams_request: Models::QueryTeamsRequest,
          options: T.nilable(Options::QueryPlatformTeamsOptions)
        ).returns(Models::QueryTeamsResponse)
      end
      def query_platform_teams(query_teams_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_teams_request: Models::QueryTeamsRequest,
          options: T.nilable(Options::QueryPlatformTeamsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::QueryTeamsResponse])
      end
      def query_platform_teams_with_http_info(query_teams_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_teams_request: Models::QueryTeamsRequest,
          options: T.nilable(Options::QueryPlatformTeamsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def query_platform_teams_with_streaming_response(query_teams_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_teams_request: Models::QueryTeamsRequest,
          options: T.nilable(Options::QueryPlatformTeamsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def query_platform_teams_as_request(query_teams_request, options = T.unsafe(nil)); end

      QUERY_PLATFORM_USERS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          query_users_request: Models::QueryUsersRequest,
          options: T.nilable(Options::QueryPlatformUsersOptions)
        ).returns(Models::QueryUsersResponse)
      end
      def query_platform_users(query_users_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_users_request: Models::QueryUsersRequest,
          options: T.nilable(Options::QueryPlatformUsersOptions)
        ).returns(::ZitadelClient::ApiResult[Models::QueryUsersResponse])
      end
      def query_platform_users_with_http_info(query_users_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_users_request: Models::QueryUsersRequest,
          options: T.nilable(Options::QueryPlatformUsersOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def query_platform_users_with_streaming_response(query_users_request, options = T.unsafe(nil)); end

      sig do
        params(
          query_users_request: Models::QueryUsersRequest,
          options: T.nilable(Options::QueryPlatformUsersOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def query_platform_users_as_request(query_users_request, options = T.unsafe(nil)); end

      REVOKE_MY_PLATFORM_CONSENT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(consent_id: String, options: T.nilable(Options::RevokeMyPlatformConsentOptions)).void }
      def revoke_my_platform_consent(consent_id, options = T.unsafe(nil)); end

      sig do
        params(
          consent_id: String,
          options: T.nilable(Options::RevokeMyPlatformConsentOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def revoke_my_platform_consent_with_http_info(consent_id, options = T.unsafe(nil)); end

      sig do
        params(
          consent_id: String,
          options: T.nilable(Options::RevokeMyPlatformConsentOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def revoke_my_platform_consent_as_request(consent_id, options = T.unsafe(nil)); end

      REVOKE_MY_PLATFORM_CONSENTS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::RevokeMyPlatformConsentsOptions)).void }
      def revoke_my_platform_consents(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::RevokeMyPlatformConsentsOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def revoke_my_platform_consents_with_http_info(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::RevokeMyPlatformConsentsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def revoke_my_platform_consents_as_request(options = T.unsafe(nil)); end

      REVOKE_MY_PLATFORM_SESSION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::RevokeMyPlatformSessionOptions)).void }
      def revoke_my_platform_session(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::RevokeMyPlatformSessionOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def revoke_my_platform_session_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::RevokeMyPlatformSessionOptions)).returns(::ZitadelClient::BuiltRequest) }
      def revoke_my_platform_session_as_request(options = T.unsafe(nil)); end

      REVOKE_PLATFORM_SESSION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(session_id: String, options: T.nilable(Options::RevokePlatformSessionOptions)).void }
      def revoke_platform_session(session_id, options = T.unsafe(nil)); end

      sig do
        params(
          session_id: String,
          options: T.nilable(Options::RevokePlatformSessionOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def revoke_platform_session_with_http_info(session_id, options = T.unsafe(nil)); end

      sig do
        params(
          session_id: String,
          options: T.nilable(Options::RevokePlatformSessionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def revoke_platform_session_as_request(session_id, options = T.unsafe(nil)); end

      REVOKE_PLATFORM_USER_CONSENTS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(user_id: String, options: T.nilable(Options::RevokePlatformUserConsentsOptions)).void }
      def revoke_platform_user_consents(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::RevokePlatformUserConsentsOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def revoke_platform_user_consents_with_http_info(user_id, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          options: T.nilable(Options::RevokePlatformUserConsentsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def revoke_platform_user_consents_as_request(user_id, options = T.unsafe(nil)); end

      SET_PLATFORM_TEAM_ROLE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          team_id: String,
          user_id: String,
          set_team_role_request: Models::SetTeamRoleRequest,
          options: T.nilable(Options::SetPlatformTeamRoleOptions)
        ).returns(Models::TeamRole)
      end
      def set_platform_team_role(team_id, user_id, set_team_role_request, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          user_id: String,
          set_team_role_request: Models::SetTeamRoleRequest,
          options: T.nilable(Options::SetPlatformTeamRoleOptions)
        ).returns(::ZitadelClient::ApiResult[Models::TeamRole])
      end
      def set_platform_team_role_with_http_info(team_id, user_id, set_team_role_request, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          user_id: String,
          set_team_role_request: Models::SetTeamRoleRequest,
          options: T.nilable(Options::SetPlatformTeamRoleOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def set_platform_team_role_with_streaming_response(team_id, user_id, set_team_role_request, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          user_id: String,
          set_team_role_request: Models::SetTeamRoleRequest,
          options: T.nilable(Options::SetPlatformTeamRoleOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def set_platform_team_role_as_request(team_id, user_id, set_team_role_request, options = T.unsafe(nil)); end

      SET_PLATFORM_USER_PASSWORD_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          user_id: String,
          set_user_password_request: Models::SetUserPasswordRequest,
          options: T.nilable(Options::SetPlatformUserPasswordOptions)
        ).void
      end
      def set_platform_user_password(user_id, set_user_password_request, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          set_user_password_request: Models::SetUserPasswordRequest,
          options: T.nilable(Options::SetPlatformUserPasswordOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def set_platform_user_password_with_http_info(user_id, set_user_password_request, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          set_user_password_request: Models::SetUserPasswordRequest,
          options: T.nilable(Options::SetPlatformUserPasswordOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def set_platform_user_password_as_request(user_id, set_user_password_request, options = T.unsafe(nil)); end

      UPDATE_MY_PLATFORM_PASSKEY_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          passkey_id: String,
          update_my_passkey_request: Models::UpdateMyPasskeyRequest,
          options: T.nilable(Options::UpdateMyPlatformPasskeyOptions)
        ).returns(Models::UserPasskey)
      end
      def update_my_platform_passkey(passkey_id, update_my_passkey_request, options = T.unsafe(nil)); end

      sig do
        params(
          passkey_id: String,
          update_my_passkey_request: Models::UpdateMyPasskeyRequest,
          options: T.nilable(Options::UpdateMyPlatformPasskeyOptions)
        ).returns(::ZitadelClient::ApiResult[Models::UserPasskey])
      end
      def update_my_platform_passkey_with_http_info(passkey_id, update_my_passkey_request, options = T.unsafe(nil)); end

      sig do
        params(
          passkey_id: String,
          update_my_passkey_request: Models::UpdateMyPasskeyRequest,
          options: T.nilable(Options::UpdateMyPlatformPasskeyOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def update_my_platform_passkey_with_streaming_response(passkey_id, update_my_passkey_request, options = T.unsafe(nil)); end

      sig do
        params(
          passkey_id: String,
          update_my_passkey_request: Models::UpdateMyPasskeyRequest,
          options: T.nilable(Options::UpdateMyPlatformPasskeyOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def update_my_platform_passkey_as_request(passkey_id, update_my_passkey_request, options = T.unsafe(nil)); end

      UPDATE_MY_PLATFORM_USER_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          patch_my_user_request: Models::PatchMyUserRequest,
          options: T.nilable(Options::UpdateMyPlatformUserOptions)
        ).returns(Models::User)
      end
      def update_my_platform_user(patch_my_user_request, options = T.unsafe(nil)); end

      sig do
        params(
          patch_my_user_request: Models::PatchMyUserRequest,
          options: T.nilable(Options::UpdateMyPlatformUserOptions)
        ).returns(::ZitadelClient::ApiResult[Models::User])
      end
      def update_my_platform_user_with_http_info(patch_my_user_request, options = T.unsafe(nil)); end

      sig do
        params(
          patch_my_user_request: Models::PatchMyUserRequest,
          options: T.nilable(Options::UpdateMyPlatformUserOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def update_my_platform_user_with_streaming_response(patch_my_user_request, options = T.unsafe(nil)); end

      sig do
        params(
          patch_my_user_request: Models::PatchMyUserRequest,
          options: T.nilable(Options::UpdateMyPlatformUserOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def update_my_platform_user_as_request(patch_my_user_request, options = T.unsafe(nil)); end

      UPDATE_PLATFORM_TEAM_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          team_id: String,
          update_team_request: Models::UpdateTeamRequest,
          options: T.nilable(Options::UpdatePlatformTeamOptions)
        ).returns(Models::TeamResponse)
      end
      def update_platform_team(team_id, update_team_request, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          update_team_request: Models::UpdateTeamRequest,
          options: T.nilable(Options::UpdatePlatformTeamOptions)
        ).returns(::ZitadelClient::ApiResult[Models::TeamResponse])
      end
      def update_platform_team_with_http_info(team_id, update_team_request, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          update_team_request: Models::UpdateTeamRequest,
          options: T.nilable(Options::UpdatePlatformTeamOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def update_platform_team_with_streaming_response(team_id, update_team_request, options = T.unsafe(nil)); end

      sig do
        params(
          team_id: String,
          update_team_request: Models::UpdateTeamRequest,
          options: T.nilable(Options::UpdatePlatformTeamOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def update_platform_team_as_request(team_id, update_team_request, options = T.unsafe(nil)); end

      UPDATE_PLATFORM_USER_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          user_id: String,
          patch_user_request: Models::PatchUserRequest,
          options: T.nilable(Options::UpdatePlatformUserOptions)
        ).returns(Models::User)
      end
      def update_platform_user(user_id, patch_user_request, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          patch_user_request: Models::PatchUserRequest,
          options: T.nilable(Options::UpdatePlatformUserOptions)
        ).returns(::ZitadelClient::ApiResult[Models::User])
      end
      def update_platform_user_with_http_info(user_id, patch_user_request, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          patch_user_request: Models::PatchUserRequest,
          options: T.nilable(Options::UpdatePlatformUserOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def update_platform_user_with_streaming_response(user_id, patch_user_request, options = T.unsafe(nil)); end

      sig do
        params(
          user_id: String,
          patch_user_request: Models::PatchUserRequest,
          options: T.nilable(Options::UpdatePlatformUserOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def update_platform_user_as_request(user_id, patch_user_request, options = T.unsafe(nil)); end
    end
  end
end
