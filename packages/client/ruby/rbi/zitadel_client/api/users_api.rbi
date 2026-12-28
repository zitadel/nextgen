# typed: true

module ZitadelClient
  module Api
    class UsersApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      COMPLETE_MY_PASSKEY_REGISTRATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          registration_id: String,
          complete_my_passkey_registration_request: Models::CompleteMyPasskeyRegistrationRequest,
          options: T.nilable(Options::CompleteMyPasskeyRegistrationOptions)
        ).returns(Models::FinishUserPasskeyRegistrationResponse)
      end
      def complete_my_passkey_registration(project_id, registration_id, complete_my_passkey_registration_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          registration_id: String,
          complete_my_passkey_registration_request: Models::CompleteMyPasskeyRegistrationRequest,
          options: T.nilable(Options::CompleteMyPasskeyRegistrationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::FinishUserPasskeyRegistrationResponse])
      end
      def complete_my_passkey_registration_with_http_info(project_id, registration_id, complete_my_passkey_registration_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          registration_id: String,
          complete_my_passkey_registration_request: Models::CompleteMyPasskeyRegistrationRequest,
          options: T.nilable(Options::CompleteMyPasskeyRegistrationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def complete_my_passkey_registration_with_streaming_response(project_id, registration_id, complete_my_passkey_registration_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          registration_id: String,
          complete_my_passkey_registration_request: Models::CompleteMyPasskeyRegistrationRequest,
          options: T.nilable(Options::CompleteMyPasskeyRegistrationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def complete_my_passkey_registration_as_request(project_id, registration_id, complete_my_passkey_registration_request, options = T.unsafe(nil)); end

      COMPLETE_USER_PASSKEY_REGISTRATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          user_id: String,
          registration_id: String,
          finish_user_passkey_registration_request: Models::FinishUserPasskeyRegistrationRequest,
          options: T.nilable(Options::CompleteUserPasskeyRegistrationOptions)
        ).returns(Models::FinishUserPasskeyRegistrationResponse)
      end
      def complete_user_passkey_registration(project_id, user_id, registration_id, finish_user_passkey_registration_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          registration_id: String,
          finish_user_passkey_registration_request: Models::FinishUserPasskeyRegistrationRequest,
          options: T.nilable(Options::CompleteUserPasskeyRegistrationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::FinishUserPasskeyRegistrationResponse])
      end
      def complete_user_passkey_registration_with_http_info(project_id, user_id, registration_id, finish_user_passkey_registration_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          registration_id: String,
          finish_user_passkey_registration_request: Models::FinishUserPasskeyRegistrationRequest,
          options: T.nilable(Options::CompleteUserPasskeyRegistrationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def complete_user_passkey_registration_with_streaming_response(project_id, user_id, registration_id, finish_user_passkey_registration_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          registration_id: String,
          finish_user_passkey_registration_request: Models::FinishUserPasskeyRegistrationRequest,
          options: T.nilable(Options::CompleteUserPasskeyRegistrationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def complete_user_passkey_registration_as_request(project_id, user_id, registration_id, finish_user_passkey_registration_request, options = T.unsafe(nil)); end

      CREATE_MY_PASSKEY_REGISTRATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          create_my_passkey_registration_request: Models::CreateMyPasskeyRegistrationRequest,
          options: Options::CreateMyPasskeyRegistrationOptions
        ).returns(Models::CreateMyPasskeyRegistrationResponse)
      end
      def create_my_passkey_registration(project_id, create_my_passkey_registration_request, options); end

      sig do
        params(
          project_id: String,
          create_my_passkey_registration_request: Models::CreateMyPasskeyRegistrationRequest,
          options: Options::CreateMyPasskeyRegistrationOptions
        ).returns(::ZitadelClient::ApiResult[Models::CreateMyPasskeyRegistrationResponse])
      end
      def create_my_passkey_registration_with_http_info(project_id, create_my_passkey_registration_request, options); end

      sig do
        params(
          project_id: String,
          create_my_passkey_registration_request: Models::CreateMyPasskeyRegistrationRequest,
          options: Options::CreateMyPasskeyRegistrationOptions
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_my_passkey_registration_with_streaming_response(project_id, create_my_passkey_registration_request, options); end

      sig do
        params(
          project_id: String,
          create_my_passkey_registration_request: Models::CreateMyPasskeyRegistrationRequest,
          options: Options::CreateMyPasskeyRegistrationOptions
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_my_passkey_registration_as_request(project_id, create_my_passkey_registration_request, options); end

      CREATE_MY_PERSONAL_ACCESS_TOKEN_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          create_personal_access_token_request: Models::CreatePersonalAccessTokenRequest,
          options: T.nilable(Options::CreateMyPersonalAccessTokenOptions)
        ).returns(Models::CreatePersonalAccessTokenResponse)
      end
      def create_my_personal_access_token(create_personal_access_token_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_personal_access_token_request: Models::CreatePersonalAccessTokenRequest,
          options: T.nilable(Options::CreateMyPersonalAccessTokenOptions)
        ).returns(::ZitadelClient::ApiResult[Models::CreatePersonalAccessTokenResponse])
      end
      def create_my_personal_access_token_with_http_info(create_personal_access_token_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_personal_access_token_request: Models::CreatePersonalAccessTokenRequest,
          options: T.nilable(Options::CreateMyPersonalAccessTokenOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_my_personal_access_token_with_streaming_response(create_personal_access_token_request, options = T.unsafe(nil)); end

      sig do
        params(
          create_personal_access_token_request: Models::CreatePersonalAccessTokenRequest,
          options: T.nilable(Options::CreateMyPersonalAccessTokenOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_my_personal_access_token_as_request(create_personal_access_token_request, options = T.unsafe(nil)); end

      CREATE_USER_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          create_user_request: Models::CreateUserRequest,
          options: T.nilable(Options::CreateUserOptions)
        ).returns(Models::User)
      end
      def create_user(project_id, create_user_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_user_request: Models::CreateUserRequest,
          options: T.nilable(Options::CreateUserOptions)
        ).returns(::ZitadelClient::ApiResult[Models::User])
      end
      def create_user_with_http_info(project_id, create_user_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_user_request: Models::CreateUserRequest,
          options: T.nilable(Options::CreateUserOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_user_with_streaming_response(project_id, create_user_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_user_request: Models::CreateUserRequest,
          options: T.nilable(Options::CreateUserOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_user_as_request(project_id, create_user_request, options = T.unsafe(nil)); end

      CREATE_USER_PASSKEY_REGISTRATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          user_id: String,
          begin_user_passkey_registration_request: Models::BeginUserPasskeyRegistrationRequest,
          options: T.nilable(Options::CreateUserPasskeyRegistrationOptions)
        ).returns(Models::BeginUserPasskeyRegistrationResponse)
      end
      def create_user_passkey_registration(project_id, user_id, begin_user_passkey_registration_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          begin_user_passkey_registration_request: Models::BeginUserPasskeyRegistrationRequest,
          options: T.nilable(Options::CreateUserPasskeyRegistrationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::BeginUserPasskeyRegistrationResponse])
      end
      def create_user_passkey_registration_with_http_info(project_id, user_id, begin_user_passkey_registration_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          begin_user_passkey_registration_request: Models::BeginUserPasskeyRegistrationRequest,
          options: T.nilable(Options::CreateUserPasskeyRegistrationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_user_passkey_registration_with_streaming_response(project_id, user_id, begin_user_passkey_registration_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          begin_user_passkey_registration_request: Models::BeginUserPasskeyRegistrationRequest,
          options: T.nilable(Options::CreateUserPasskeyRegistrationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_user_passkey_registration_as_request(project_id, user_id, begin_user_passkey_registration_request, options = T.unsafe(nil)); end

      DELETE_MY_IDENTITY_LINK_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          identity_link_id: String,
          project_id: String,
          options: T.nilable(Options::DeleteMyIdentityLinkOptions)
        ).void
      end
      def delete_my_identity_link(identity_link_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          identity_link_id: String,
          project_id: String,
          options: T.nilable(Options::DeleteMyIdentityLinkOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def delete_my_identity_link_with_http_info(identity_link_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          identity_link_id: String,
          project_id: String,
          options: T.nilable(Options::DeleteMyIdentityLinkOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def delete_my_identity_link_as_request(identity_link_id, project_id, options = T.unsafe(nil)); end

      DELETE_MY_PASSKEY_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(passkey_id: String, project_id: String, options: T.nilable(Options::DeleteMyPasskeyOptions)).void }
      def delete_my_passkey(passkey_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          passkey_id: String,
          project_id: String,
          options: T.nilable(Options::DeleteMyPasskeyOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def delete_my_passkey_with_http_info(passkey_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          passkey_id: String,
          project_id: String,
          options: T.nilable(Options::DeleteMyPasskeyOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def delete_my_passkey_as_request(passkey_id, project_id, options = T.unsafe(nil)); end

      DELETE_USER_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(project_id: String, user_id: String, options: T.nilable(Options::DeleteUserOptions)).void }
      def delete_user(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::DeleteUserOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def delete_user_with_http_info(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::DeleteUserOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def delete_user_as_request(project_id, user_id, options = T.unsafe(nil)); end

      DELETE_USER_PASSKEY_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          user_id: String,
          passkey_id: String,
          options: T.nilable(Options::DeleteUserPasskeyOptions)
        ).void
      end
      def delete_user_passkey(project_id, user_id, passkey_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          passkey_id: String,
          options: T.nilable(Options::DeleteUserPasskeyOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def delete_user_passkey_with_http_info(project_id, user_id, passkey_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          passkey_id: String,
          options: T.nilable(Options::DeleteUserPasskeyOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def delete_user_passkey_as_request(project_id, user_id, passkey_id, options = T.unsafe(nil)); end

      GET_MY_PASSWORD_STATE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetMyPasswordStateOptions)
        ).returns(Models::UserPasswordState)
      end
      def get_my_password_state(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetMyPasswordStateOptions)
        ).returns(::ZitadelClient::ApiResult[Models::UserPasswordState])
      end
      def get_my_password_state_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetMyPasswordStateOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_my_password_state_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetMyPasswordStateOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_my_password_state_as_request(project_id, options = T.unsafe(nil)); end

      GET_MY_USER_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(project_id: String, options: T.nilable(Options::GetMyUserOptions)).returns(Models::User) }
      def get_my_user(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetMyUserOptions)
        ).returns(::ZitadelClient::ApiResult[Models::User])
      end
      def get_my_user_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetMyUserOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_my_user_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetMyUserOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_my_user_as_request(project_id, options = T.unsafe(nil)); end

      GET_MY_USER_SCHEMA_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(project_id: String, options: T.nilable(Options::GetMyUserSchemaOptions)).returns(Models::Schema) }
      def get_my_user_schema(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetMyUserSchemaOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Schema])
      end
      def get_my_user_schema_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetMyUserSchemaOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_my_user_schema_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::GetMyUserSchemaOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_my_user_schema_as_request(project_id, options = T.unsafe(nil)); end

      GET_USER_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::GetUserOptions)
        ).returns(Models::User)
      end
      def get_user(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::GetUserOptions)
        ).returns(::ZitadelClient::ApiResult[Models::User])
      end
      def get_user_with_http_info(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::GetUserOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_user_with_streaming_response(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::GetUserOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_user_as_request(project_id, user_id, options = T.unsafe(nil)); end

      GET_USER_PASSWORD_STATE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::GetUserPasswordStateOptions)
        ).returns(Models::UserPasswordState)
      end
      def get_user_password_state(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::GetUserPasswordStateOptions)
        ).returns(::ZitadelClient::ApiResult[Models::UserPasswordState])
      end
      def get_user_password_state_with_http_info(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::GetUserPasswordStateOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_user_password_state_with_streaming_response(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::GetUserPasswordStateOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_user_password_state_as_request(project_id, user_id, options = T.unsafe(nil)); end

      LIST_MY_CONSENTS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyConsentsOptions)
        ).returns(Models::ListMyConsentsResponse)
      end
      def list_my_consents(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyConsentsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListMyConsentsResponse])
      end
      def list_my_consents_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyConsentsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_my_consents_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyConsentsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_my_consents_as_request(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyConsentsOptions)
        ).returns(::ZitadelClient::Paginator[Models::Consent, String])
      end
      def list_my_consents_pages(project_id, options = T.unsafe(nil)); end

      LIST_MY_IDENTITY_LINKS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyIdentityLinksOptions)
        ).returns(Models::ListUserIdentityLinksResponse)
      end
      def list_my_identity_links(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyIdentityLinksOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListUserIdentityLinksResponse])
      end
      def list_my_identity_links_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyIdentityLinksOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_my_identity_links_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyIdentityLinksOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_my_identity_links_as_request(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyIdentityLinksOptions)
        ).returns(::ZitadelClient::Paginator[Models::UserIdentityLink, String])
      end
      def list_my_identity_links_pages(project_id, options = T.unsafe(nil)); end

      LIST_MY_PASSKEYS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyPasskeysOptions)
        ).returns(Models::ListUserPasskeysResponse)
      end
      def list_my_passkeys(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyPasskeysOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListUserPasskeysResponse])
      end
      def list_my_passkeys_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyPasskeysOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_my_passkeys_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyPasskeysOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_my_passkeys_as_request(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyPasskeysOptions)
        ).returns(::ZitadelClient::Paginator[Models::UserPasskey, String])
      end
      def list_my_passkeys_pages(project_id, options = T.unsafe(nil)); end

      LIST_MY_PERSONAL_ACCESS_TOKENS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          options: T.nilable(Options::ListMyPersonalAccessTokensOptions)
        ).returns(Models::ListPersonalAccessTokensResponse)
      end
      def list_my_personal_access_tokens(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListMyPersonalAccessTokensOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListPersonalAccessTokensResponse])
      end
      def list_my_personal_access_tokens_with_http_info(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListMyPersonalAccessTokensOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_my_personal_access_tokens_with_streaming_response(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListMyPersonalAccessTokensOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_my_personal_access_tokens_as_request(options = T.unsafe(nil)); end

      sig do
        params(
          options: T.nilable(Options::ListMyPersonalAccessTokensOptions)
        ).returns(::ZitadelClient::Paginator[Models::PersonalAccessToken, String])
      end
      def list_my_personal_access_tokens_pages(options = T.unsafe(nil)); end

      LIST_MY_SESSIONS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMySessionsOptions)
        ).returns(Models::QuerySessionsResponse)
      end
      def list_my_sessions(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMySessionsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::QuerySessionsResponse])
      end
      def list_my_sessions_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMySessionsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_my_sessions_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMySessionsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_my_sessions_as_request(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMySessionsOptions)
        ).returns(::ZitadelClient::Paginator[Models::SessionResponse, String])
      end
      def list_my_sessions_pages(project_id, options = T.unsafe(nil)); end

      LIST_MY_TEAMS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyTeamsOptions)
        ).returns(Models::ListUserTeamsResponse)
      end
      def list_my_teams(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyTeamsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListUserTeamsResponse])
      end
      def list_my_teams_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyTeamsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_my_teams_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyTeamsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_my_teams_as_request(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListMyTeamsOptions)
        ).returns(::ZitadelClient::Paginator[Models::UserTeam, String])
      end
      def list_my_teams_pages(project_id, options = T.unsafe(nil)); end

      LIST_USER_IDENTITY_LINKS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::ListUserIdentityLinksOptions)
        ).returns(Models::ListUserIdentityLinksResponse)
      end
      def list_user_identity_links(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::ListUserIdentityLinksOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListUserIdentityLinksResponse])
      end
      def list_user_identity_links_with_http_info(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::ListUserIdentityLinksOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_user_identity_links_with_streaming_response(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::ListUserIdentityLinksOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_user_identity_links_as_request(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::ListUserIdentityLinksOptions)
        ).returns(::ZitadelClient::Paginator[Models::UserIdentityLink, String])
      end
      def list_user_identity_links_pages(project_id, user_id, options = T.unsafe(nil)); end

      LIST_USER_PASSKEYS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::ListUserPasskeysOptions)
        ).returns(Models::ListUserPasskeysResponse)
      end
      def list_user_passkeys(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::ListUserPasskeysOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListUserPasskeysResponse])
      end
      def list_user_passkeys_with_http_info(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::ListUserPasskeysOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_user_passkeys_with_streaming_response(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::ListUserPasskeysOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_user_passkeys_as_request(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::ListUserPasskeysOptions)
        ).returns(::ZitadelClient::Paginator[Models::UserPasskey, String])
      end
      def list_user_passkeys_pages(project_id, user_id, options = T.unsafe(nil)); end

      LIST_USER_TEAMS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::ListUserTeamsOptions)
        ).returns(Models::ListUserTeamsResponse)
      end
      def list_user_teams(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::ListUserTeamsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListUserTeamsResponse])
      end
      def list_user_teams_with_http_info(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::ListUserTeamsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_user_teams_with_streaming_response(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::ListUserTeamsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_user_teams_as_request(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::ListUserTeamsOptions)
        ).returns(::ZitadelClient::Paginator[Models::UserTeam, String])
      end
      def list_user_teams_pages(project_id, user_id, options = T.unsafe(nil)); end

      QUERY_USERS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          query_users_request: Models::QueryUsersRequest,
          options: T.nilable(Options::QueryUsersOptions)
        ).returns(Models::QueryUsersResponse)
      end
      def query_users(project_id, query_users_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_users_request: Models::QueryUsersRequest,
          options: T.nilable(Options::QueryUsersOptions)
        ).returns(::ZitadelClient::ApiResult[Models::QueryUsersResponse])
      end
      def query_users_with_http_info(project_id, query_users_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_users_request: Models::QueryUsersRequest,
          options: T.nilable(Options::QueryUsersOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def query_users_with_streaming_response(project_id, query_users_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_users_request: Models::QueryUsersRequest,
          options: T.nilable(Options::QueryUsersOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def query_users_as_request(project_id, query_users_request, options = T.unsafe(nil)); end

      REVOKE_MY_CONSENT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(consent_id: String, project_id: String, options: T.nilable(Options::RevokeMyConsentOptions)).void }
      def revoke_my_consent(consent_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          consent_id: String,
          project_id: String,
          options: T.nilable(Options::RevokeMyConsentOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def revoke_my_consent_with_http_info(consent_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          consent_id: String,
          project_id: String,
          options: T.nilable(Options::RevokeMyConsentOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def revoke_my_consent_as_request(consent_id, project_id, options = T.unsafe(nil)); end

      REVOKE_MY_CONSENTS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(project_id: String, options: T.nilable(Options::RevokeMyConsentsOptions)).void }
      def revoke_my_consents(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::RevokeMyConsentsOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def revoke_my_consents_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::RevokeMyConsentsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def revoke_my_consents_as_request(project_id, options = T.unsafe(nil)); end

      REVOKE_MY_PERSONAL_ACCESS_TOKEN_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          personal_access_token_id: String,
          options: T.nilable(Options::RevokeMyPersonalAccessTokenOptions)
        ).void
      end
      def revoke_my_personal_access_token(personal_access_token_id, options = T.unsafe(nil)); end

      sig do
        params(
          personal_access_token_id: String,
          options: T.nilable(Options::RevokeMyPersonalAccessTokenOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def revoke_my_personal_access_token_with_http_info(personal_access_token_id, options = T.unsafe(nil)); end

      sig do
        params(
          personal_access_token_id: String,
          options: T.nilable(Options::RevokeMyPersonalAccessTokenOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def revoke_my_personal_access_token_as_request(personal_access_token_id, options = T.unsafe(nil)); end

      REVOKE_USER_CONSENTS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(project_id: String, user_id: String, options: T.nilable(Options::RevokeUserConsentsOptions)).void }
      def revoke_user_consents(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::RevokeUserConsentsOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def revoke_user_consents_with_http_info(project_id, user_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          options: T.nilable(Options::RevokeUserConsentsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def revoke_user_consents_as_request(project_id, user_id, options = T.unsafe(nil)); end

      SET_USER_PASSWORD_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          user_id: String,
          set_user_password_request: Models::SetUserPasswordRequest,
          options: T.nilable(Options::SetUserPasswordOptions)
        ).void
      end
      def set_user_password(project_id, user_id, set_user_password_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          set_user_password_request: Models::SetUserPasswordRequest,
          options: T.nilable(Options::SetUserPasswordOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def set_user_password_with_http_info(project_id, user_id, set_user_password_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          set_user_password_request: Models::SetUserPasswordRequest,
          options: T.nilable(Options::SetUserPasswordOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def set_user_password_as_request(project_id, user_id, set_user_password_request, options = T.unsafe(nil)); end

      UPDATE_MY_PASSKEY_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          passkey_id: String,
          project_id: String,
          update_my_passkey_request: Models::UpdateMyPasskeyRequest,
          options: T.nilable(Options::UpdateMyPasskeyOptions)
        ).returns(Models::UserPasskey)
      end
      def update_my_passkey(passkey_id, project_id, update_my_passkey_request, options = T.unsafe(nil)); end

      sig do
        params(
          passkey_id: String,
          project_id: String,
          update_my_passkey_request: Models::UpdateMyPasskeyRequest,
          options: T.nilable(Options::UpdateMyPasskeyOptions)
        ).returns(::ZitadelClient::ApiResult[Models::UserPasskey])
      end
      def update_my_passkey_with_http_info(passkey_id, project_id, update_my_passkey_request, options = T.unsafe(nil)); end

      sig do
        params(
          passkey_id: String,
          project_id: String,
          update_my_passkey_request: Models::UpdateMyPasskeyRequest,
          options: T.nilable(Options::UpdateMyPasskeyOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def update_my_passkey_with_streaming_response(passkey_id, project_id, update_my_passkey_request, options = T.unsafe(nil)); end

      sig do
        params(
          passkey_id: String,
          project_id: String,
          update_my_passkey_request: Models::UpdateMyPasskeyRequest,
          options: T.nilable(Options::UpdateMyPasskeyOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def update_my_passkey_as_request(passkey_id, project_id, update_my_passkey_request, options = T.unsafe(nil)); end

      UPDATE_MY_USER_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          patch_my_user_request: Models::PatchMyUserRequest,
          options: T.nilable(Options::UpdateMyUserOptions)
        ).returns(Models::User)
      end
      def update_my_user(project_id, patch_my_user_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          patch_my_user_request: Models::PatchMyUserRequest,
          options: T.nilable(Options::UpdateMyUserOptions)
        ).returns(::ZitadelClient::ApiResult[Models::User])
      end
      def update_my_user_with_http_info(project_id, patch_my_user_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          patch_my_user_request: Models::PatchMyUserRequest,
          options: T.nilable(Options::UpdateMyUserOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def update_my_user_with_streaming_response(project_id, patch_my_user_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          patch_my_user_request: Models::PatchMyUserRequest,
          options: T.nilable(Options::UpdateMyUserOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def update_my_user_as_request(project_id, patch_my_user_request, options = T.unsafe(nil)); end

      UPDATE_USER_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          user_id: String,
          patch_user_request: Models::PatchUserRequest,
          options: T.nilable(Options::UpdateUserOptions)
        ).returns(Models::User)
      end
      def update_user(project_id, user_id, patch_user_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          patch_user_request: Models::PatchUserRequest,
          options: T.nilable(Options::UpdateUserOptions)
        ).returns(::ZitadelClient::ApiResult[Models::User])
      end
      def update_user_with_http_info(project_id, user_id, patch_user_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          patch_user_request: Models::PatchUserRequest,
          options: T.nilable(Options::UpdateUserOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def update_user_with_streaming_response(project_id, user_id, patch_user_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          user_id: String,
          patch_user_request: Models::PatchUserRequest,
          options: T.nilable(Options::UpdateUserOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def update_user_as_request(project_id, user_id, patch_user_request, options = T.unsafe(nil)); end
    end
  end
end
