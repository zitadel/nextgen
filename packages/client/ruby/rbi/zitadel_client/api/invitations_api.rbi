# typed: true

module ZitadelClient
  module Api
    class InvitationsApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      ACCEPT_INVITATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          invitation_token_request: Models::InvitationTokenRequest,
          options: T.nilable(Options::AcceptInvitationOptions)
        ).returns(Models::Invitation)
      end
      def accept_invitation(invitation_token_request, options = T.unsafe(nil)); end

      sig do
        params(
          invitation_token_request: Models::InvitationTokenRequest,
          options: T.nilable(Options::AcceptInvitationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Invitation])
      end
      def accept_invitation_with_http_info(invitation_token_request, options = T.unsafe(nil)); end

      sig do
        params(
          invitation_token_request: Models::InvitationTokenRequest,
          options: T.nilable(Options::AcceptInvitationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def accept_invitation_with_streaming_response(invitation_token_request, options = T.unsafe(nil)); end

      sig do
        params(
          invitation_token_request: Models::InvitationTokenRequest,
          options: T.nilable(Options::AcceptInvitationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def accept_invitation_as_request(invitation_token_request, options = T.unsafe(nil)); end

      CANCEL_INVITATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          invitation_id: String,
          project_id: String,
          options: T.nilable(Options::CancelInvitationOptions)
        ).void
      end
      def cancel_invitation(invitation_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          invitation_id: String,
          project_id: String,
          options: T.nilable(Options::CancelInvitationOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def cancel_invitation_with_http_info(invitation_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          invitation_id: String,
          project_id: String,
          options: T.nilable(Options::CancelInvitationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def cancel_invitation_as_request(invitation_id, project_id, options = T.unsafe(nil)); end

      CREATE_INVITATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          create_invitation_request: Models::CreateInvitationRequest,
          options: T.nilable(Options::CreateInvitationOptions)
        ).returns(Models::CreateInvitationResponse)
      end
      def create_invitation(project_id, create_invitation_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_invitation_request: Models::CreateInvitationRequest,
          options: T.nilable(Options::CreateInvitationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::CreateInvitationResponse])
      end
      def create_invitation_with_http_info(project_id, create_invitation_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_invitation_request: Models::CreateInvitationRequest,
          options: T.nilable(Options::CreateInvitationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_invitation_with_streaming_response(project_id, create_invitation_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_invitation_request: Models::CreateInvitationRequest,
          options: T.nilable(Options::CreateInvitationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_invitation_as_request(project_id, create_invitation_request, options = T.unsafe(nil)); end

      GET_INVITATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          invitation_id: String,
          project_id: String,
          options: T.nilable(Options::GetInvitationOptions)
        ).returns(Models::Invitation)
      end
      def get_invitation(invitation_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          invitation_id: String,
          project_id: String,
          options: T.nilable(Options::GetInvitationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Invitation])
      end
      def get_invitation_with_http_info(invitation_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          invitation_id: String,
          project_id: String,
          options: T.nilable(Options::GetInvitationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_invitation_with_streaming_response(invitation_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          invitation_id: String,
          project_id: String,
          options: T.nilable(Options::GetInvitationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_invitation_as_request(invitation_id, project_id, options = T.unsafe(nil)); end

      LIST_INVITATIONS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListInvitationsOptions)
        ).returns(Models::ListInvitationsResponse)
      end
      def list_invitations(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListInvitationsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListInvitationsResponse])
      end
      def list_invitations_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListInvitationsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_invitations_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListInvitationsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_invitations_as_request(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListInvitationsOptions)
        ).returns(::ZitadelClient::Paginator[Models::Invitation, String])
      end
      def list_invitations_pages(project_id, options = T.unsafe(nil)); end

      LOOKUP_INVITATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          invitation_token_request: Models::InvitationTokenRequest,
          options: T.nilable(Options::LookupInvitationOptions)
        ).returns(Models::InvitationLookupResponse)
      end
      def lookup_invitation(invitation_token_request, options = T.unsafe(nil)); end

      sig do
        params(
          invitation_token_request: Models::InvitationTokenRequest,
          options: T.nilable(Options::LookupInvitationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::InvitationLookupResponse])
      end
      def lookup_invitation_with_http_info(invitation_token_request, options = T.unsafe(nil)); end

      sig do
        params(
          invitation_token_request: Models::InvitationTokenRequest,
          options: T.nilable(Options::LookupInvitationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def lookup_invitation_with_streaming_response(invitation_token_request, options = T.unsafe(nil)); end

      sig do
        params(
          invitation_token_request: Models::InvitationTokenRequest,
          options: T.nilable(Options::LookupInvitationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def lookup_invitation_as_request(invitation_token_request, options = T.unsafe(nil)); end

      REJECT_INVITATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          invitation_token_request: Models::InvitationTokenRequest,
          options: T.nilable(Options::RejectInvitationOptions)
        ).returns(Models::Invitation)
      end
      def reject_invitation(invitation_token_request, options = T.unsafe(nil)); end

      sig do
        params(
          invitation_token_request: Models::InvitationTokenRequest,
          options: T.nilable(Options::RejectInvitationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Invitation])
      end
      def reject_invitation_with_http_info(invitation_token_request, options = T.unsafe(nil)); end

      sig do
        params(
          invitation_token_request: Models::InvitationTokenRequest,
          options: T.nilable(Options::RejectInvitationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def reject_invitation_with_streaming_response(invitation_token_request, options = T.unsafe(nil)); end

      sig do
        params(
          invitation_token_request: Models::InvitationTokenRequest,
          options: T.nilable(Options::RejectInvitationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def reject_invitation_as_request(invitation_token_request, options = T.unsafe(nil)); end
    end
  end
end
