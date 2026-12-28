# typed: true

module ZitadelClient
  module Api
    class SystemApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      GET_LIVE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::GetLiveOptions)).void }
      def get_live(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::GetLiveOptions)).returns(::ZitadelClient::ApiResult[NilClass]) }
      def get_live_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::GetLiveOptions)).returns(::ZitadelClient::BuiltRequest) }
      def get_live_as_request(options = T.unsafe(nil)); end

      GET_READY_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(options: T.nilable(Options::GetReadyOptions)).void }
      def get_ready(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::GetReadyOptions)).returns(::ZitadelClient::ApiResult[NilClass]) }
      def get_ready_with_http_info(options = T.unsafe(nil)); end

      sig { params(options: T.nilable(Options::GetReadyOptions)).returns(::ZitadelClient::BuiltRequest) }
      def get_ready_as_request(options = T.unsafe(nil)); end
    end
  end
end
