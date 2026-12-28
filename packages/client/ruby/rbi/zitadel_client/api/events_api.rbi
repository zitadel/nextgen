# typed: true

module ZitadelClient
  module Api
    class EventsApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      GET_EVENT_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          event_id: String,
          project_id: String,
          options: T.nilable(Options::GetEventOptions)
        ).returns(Models::Event)
      end
      def get_event(event_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          event_id: String,
          project_id: String,
          options: T.nilable(Options::GetEventOptions)
        ).returns(::ZitadelClient::ApiResult[Models::Event])
      end
      def get_event_with_http_info(event_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          event_id: String,
          project_id: String,
          options: T.nilable(Options::GetEventOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_event_with_streaming_response(event_id, project_id, options = T.unsafe(nil)); end

      sig do
        params(
          event_id: String,
          project_id: String,
          options: T.nilable(Options::GetEventOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_event_as_request(event_id, project_id, options = T.unsafe(nil)); end

      LIST_EVENTS_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListEventsOptions)
        ).returns(Models::ListEventsResponse)
      end
      def list_events(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListEventsOptions)
        ).returns(::ZitadelClient::ApiResult[Models::ListEventsResponse])
      end
      def list_events_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListEventsOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_events_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListEventsOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_events_as_request(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListEventsOptions)
        ).returns(::ZitadelClient::Paginator[Models::Event, String])
      end
      def list_events_pages(project_id, options = T.unsafe(nil)); end
    end
  end
end
