# typed: true

module ZitadelClient
  module Api
    class SignInApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      CREATE_SIGN_IN_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          create_sign_in_request: Models::CreateSignInRequest,
          options: T.nilable(Options::CreateSignInOptions)
        ).returns(Models::SignInResponse)
      end
      def create_sign_in(project_id, create_sign_in_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_sign_in_request: Models::CreateSignInRequest,
          options: T.nilable(Options::CreateSignInOptions)
        ).returns(::ZitadelClient::ApiResult[Models::SignInResponse])
      end
      def create_sign_in_with_http_info(project_id, create_sign_in_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_sign_in_request: Models::CreateSignInRequest,
          options: T.nilable(Options::CreateSignInOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_sign_in_with_streaming_response(project_id, create_sign_in_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_sign_in_request: Models::CreateSignInRequest,
          options: T.nilable(Options::CreateSignInOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_sign_in_as_request(project_id, create_sign_in_request, options = T.unsafe(nil)); end

      CREATE_SIGN_UP_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          create_sign_up_request: Models::CreateSignUpRequest,
          options: T.nilable(Options::CreateSignUpOptions)
        ).returns(Models::SignInResponse)
      end
      def create_sign_up(project_id, create_sign_up_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_sign_up_request: Models::CreateSignUpRequest,
          options: T.nilable(Options::CreateSignUpOptions)
        ).returns(::ZitadelClient::ApiResult[Models::SignInResponse])
      end
      def create_sign_up_with_http_info(project_id, create_sign_up_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_sign_up_request: Models::CreateSignUpRequest,
          options: T.nilable(Options::CreateSignUpOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def create_sign_up_with_streaming_response(project_id, create_sign_up_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          create_sign_up_request: Models::CreateSignUpRequest,
          options: T.nilable(Options::CreateSignUpOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def create_sign_up_as_request(project_id, create_sign_up_request, options = T.unsafe(nil)); end

      VERIFY_SIGN_IN_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          attempt_id: String,
          verify_sign_in_request: Models::VerifySignInRequest,
          options: T.nilable(Options::VerifySignInOptions)
        ).returns(Models::SignInResponse)
      end
      def verify_sign_in(project_id, attempt_id, verify_sign_in_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          attempt_id: String,
          verify_sign_in_request: Models::VerifySignInRequest,
          options: T.nilable(Options::VerifySignInOptions)
        ).returns(::ZitadelClient::ApiResult[Models::SignInResponse])
      end
      def verify_sign_in_with_http_info(project_id, attempt_id, verify_sign_in_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          attempt_id: String,
          verify_sign_in_request: Models::VerifySignInRequest,
          options: T.nilable(Options::VerifySignInOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def verify_sign_in_with_streaming_response(project_id, attempt_id, verify_sign_in_request, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          attempt_id: String,
          verify_sign_in_request: Models::VerifySignInRequest,
          options: T.nilable(Options::VerifySignInOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def verify_sign_in_as_request(project_id, attempt_id, verify_sign_in_request, options = T.unsafe(nil)); end
    end
  end
end
