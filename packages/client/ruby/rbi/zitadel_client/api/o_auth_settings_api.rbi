# typed: true

module ZitadelClient
  module Api
    class OAuthSettingsApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      GET_O_AUTH_SETTINGS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          oauth_settings_id: String,
          options: T.nilable(Options::GetOAuthSettingsOptions)
        ).returns(Models::OauthSettingsRevisionResponse)
      end
      def get_o_auth_settings(project_id, oauth_settings_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          oauth_settings_id: String,
          options: T.nilable(Options::GetOAuthSettingsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::OauthSettingsRevisionResponse])
      end
      def get_o_auth_settings_with_http_info(project_id, oauth_settings_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          oauth_settings_id: String,
          options: T.nilable(Options::GetOAuthSettingsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_o_auth_settings_with_streaming_response(project_id, oauth_settings_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          oauth_settings_id: String,
          options: T.nilable(Options::GetOAuthSettingsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_o_auth_settings_as_request(project_id, oauth_settings_id, options = T.unsafe(nil)); end
    end
  end
end
