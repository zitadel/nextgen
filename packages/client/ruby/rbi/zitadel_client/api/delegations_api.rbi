# typed: true

module ZitadelClient
  module Api
    class DelegationsApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      GET_DELEGATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          delegation_id: String,
          project_id: String,
          options: T.nilable(Options::GetDelegationOptions)
        ).returns(Models::Delegation)
      end
      def get_delegation(delegation_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          delegation_id: String,
          project_id: String,
          options: T.nilable(Options::GetDelegationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Delegation])
      end
      def get_delegation_with_http_info(delegation_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          delegation_id: String,
          project_id: String,
          options: T.nilable(Options::GetDelegationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_delegation_with_streaming_response(delegation_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          delegation_id: String,
          project_id: String,
          options: T.nilable(Options::GetDelegationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_delegation_as_request(delegation_id, project_id, options = T.unsafe(nil)); end

      QUERY_DELEGATIONS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          query_delegations_request: Models::QueryDelegationsRequest,
          options: T.nilable(Options::QueryDelegationsOptions)
        ).returns(Models::QueryDelegationsResponse)
      end
      def query_delegations(project_id, query_delegations_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_delegations_request: Models::QueryDelegationsRequest,
          options: T.nilable(Options::QueryDelegationsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::QueryDelegationsResponse])
      end
      def query_delegations_with_http_info(project_id, query_delegations_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_delegations_request: Models::QueryDelegationsRequest,
          options: T.nilable(Options::QueryDelegationsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def query_delegations_with_streaming_response(project_id, query_delegations_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          query_delegations_request: Models::QueryDelegationsRequest,
          options: T.nilable(Options::QueryDelegationsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def query_delegations_as_request(project_id, query_delegations_request, options = T.unsafe(nil)); end

      REVOKE_DELEGATION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          delegation_id: String,
          project_id: String,
          options: T.nilable(Options::RevokeDelegationOptions)
        ).returns(Models::Delegation)
      end
      def revoke_delegation(delegation_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          delegation_id: String,
          project_id: String,
          options: T.nilable(Options::RevokeDelegationOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Delegation])
      end
      def revoke_delegation_with_http_info(delegation_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          delegation_id: String,
          project_id: String,
          options: T.nilable(Options::RevokeDelegationOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def revoke_delegation_with_streaming_response(delegation_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          delegation_id: String,
          project_id: String,
          options: T.nilable(Options::RevokeDelegationOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def revoke_delegation_as_request(delegation_id, project_id, options = T.unsafe(nil)); end
    end
  end
end
