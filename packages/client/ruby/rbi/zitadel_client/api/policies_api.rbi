# typed: true

module ZitadelClient
  module Api
    class PoliciesApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      EVALUATE_POLICY_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          evaluate_policy_request: Models::EvaluatePolicyRequest,
          options: T.nilable(Options::EvaluatePolicyOptions)
        ).returns(Models::EvaluatePolicyResponse)
      end
      def evaluate_policy(project_id, evaluate_policy_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          evaluate_policy_request: Models::EvaluatePolicyRequest,
          options: T.nilable(Options::EvaluatePolicyOptions)
        ).returns(::ZitadelClient::ApiResult[Models::EvaluatePolicyResponse])
      end
      def evaluate_policy_with_http_info(project_id, evaluate_policy_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          evaluate_policy_request: Models::EvaluatePolicyRequest,
          options: T.nilable(Options::EvaluatePolicyOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def evaluate_policy_with_streaming_response(project_id, evaluate_policy_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          evaluate_policy_request: Models::EvaluatePolicyRequest,
          options: T.nilable(Options::EvaluatePolicyOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def evaluate_policy_as_request(project_id, evaluate_policy_request, options = T.unsafe(nil)); end

      GET_POLICY_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          policy_id: String,
          options: T.nilable(Options::GetPolicyOptions)
        ).returns(Models::Policy)
      end
      def get_policy(project_id, policy_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          policy_id: String,
          options: T.nilable(Options::GetPolicyOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Policy])
      end
      def get_policy_with_http_info(project_id, policy_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          policy_id: String,
          options: T.nilable(Options::GetPolicyOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_policy_with_streaming_response(project_id, policy_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          policy_id: String,
          options: T.nilable(Options::GetPolicyOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_policy_as_request(project_id, policy_id, options = T.unsafe(nil)); end

      GET_POLICY_REVISION_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          revision_id: String,
          options: T.nilable(Options::GetPolicyRevisionOptions)
        ).returns(Models::Policy)
      end
      def get_policy_revision(project_id, revision_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          revision_id: String,
          options: T.nilable(Options::GetPolicyRevisionOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Policy])
      end
      def get_policy_revision_with_http_info(project_id, revision_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          revision_id: String,
          options: T.nilable(Options::GetPolicyRevisionOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_policy_revision_with_streaming_response(project_id, revision_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          revision_id: String,
          options: T.nilable(Options::GetPolicyRevisionOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_policy_revision_as_request(project_id, revision_id, options = T.unsafe(nil)); end

      LIST_POLICIES_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListPoliciesOptions)
        ).returns(Models::ListPoliciesResponse)
      end
      def list_policies(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListPoliciesOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListPoliciesResponse])
      end
      def list_policies_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListPoliciesOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_policies_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListPoliciesOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_policies_as_request(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListPoliciesOptions)
        ).returns(::ZitadelClient::Paginator[Models::Policy, String])
      end
      def list_policies_pages(project_id, options = T.unsafe(nil)); end

      LIST_POLICY_REVISIONS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          policy_id: String,
          options: T.nilable(Options::ListPolicyRevisionsOptions)
        ).returns(Models::ListPolicyRevisionsResponse)
      end
      def list_policy_revisions(project_id, policy_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          policy_id: String,
          options: T.nilable(Options::ListPolicyRevisionsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListPolicyRevisionsResponse])
      end
      def list_policy_revisions_with_http_info(project_id, policy_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          policy_id: String,
          options: T.nilable(Options::ListPolicyRevisionsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_policy_revisions_with_streaming_response(project_id, policy_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          policy_id: String,
          options: T.nilable(Options::ListPolicyRevisionsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_policy_revisions_as_request(project_id, policy_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          policy_id: String,
          options: T.nilable(Options::ListPolicyRevisionsOptions)
        ).returns(::ZitadelClient::Paginator[Models::Policy, String])
      end
      def list_policy_revisions_pages(project_id, policy_id, options = T.unsafe(nil)); end

      PUBLISH_POLICY_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          publish_policy_request: Models::PublishPolicyRequest,
          options: T.nilable(Options::PublishPolicyOptions)
        ).returns(Models::Policy)
      end
      def publish_policy(project_id, publish_policy_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          publish_policy_request: Models::PublishPolicyRequest,
          options: T.nilable(Options::PublishPolicyOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Policy])
      end
      def publish_policy_with_http_info(project_id, publish_policy_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          publish_policy_request: Models::PublishPolicyRequest,
          options: T.nilable(Options::PublishPolicyOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def publish_policy_with_streaming_response(project_id, publish_policy_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          publish_policy_request: Models::PublishPolicyRequest,
          options: T.nilable(Options::PublishPolicyOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def publish_policy_as_request(project_id, publish_policy_request, options = T.unsafe(nil)); end
    end
  end
end
