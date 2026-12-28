# typed: true

module ZitadelClient
  module Api
    module Options
      # Required parameters have non-optional keyword arguments;
      # optional parameters default to nil.  The attr_reader types
      # are nullable only for optional parameters.  Instances are
      # frozen after construction, so only readers are exposed.
      class ListPlatformEventsOptions
        sig { returns(T.nilable(T::Array[String])) }
        attr_reader :category

        sig { returns(T.nilable(T::Array[String])) }
        attr_reader :event_type

        sig { returns(T.nilable(String)) }
        attr_reader :actor_id

        sig { returns(T.nilable(String)) }
        attr_reader :user_id

        sig { returns(T.nilable(String)) }
        attr_reader :client_id

        sig { returns(T.nilable(String)) }
        attr_reader :session_id

        sig { returns(T.nilable(String)) }
        attr_reader :flow_id

        sig { returns(T.nilable(String)) }
        attr_reader :correlation_id

        sig { returns(T.nilable(String)) }
        attr_reader :request_id

        sig { returns(T.nilable(String)) }
        attr_reader :fingerprint

        sig { returns(T.nilable(String)) }
        attr_reader :entity_type

        sig { returns(T.nilable(String)) }
        attr_reader :entity_id

        sig { returns(T.nilable(String)) }
        attr_reader :team_id

        sig { returns(T.nilable(T::Array[String])) }
        attr_reader :operation_id

        sig { returns(T.nilable(T::Array[String])) }
        attr_reader :status_class

        sig { returns(T.nilable(Time)) }
        attr_reader :created_after

        sig { returns(T.nilable(Time)) }
        attr_reader :created_before

        sig { returns(T.nilable(String)) }
        attr_reader :order

        sig { returns(T.nilable(String)) }
        attr_reader :page_token

        sig { returns(T.nilable(Integer)) }
        attr_reader :limit

        sig { returns(T.nilable(Numeric)) }
        attr_reader :timeout

        sig { returns(T.nilable(T::Hash[String, String])) }
        attr_reader :headers

        sig { returns(T.nilable(Integer)) }
        attr_reader :max_retries

        sig { returns(T.nilable(String)) }
        attr_reader :raw_query

        sig { returns(T.nilable(T::Hash[String, T.untyped])) }
        attr_reader :raw_body

        sig { returns(T.nilable(T::Array[String])) }
        attr_reader :omit_headers

        sig { returns(T.nilable(String)) }
        attr_reader :request_url

        sig { returns(T.nilable(T.proc.params(arg0: ::ZitadelClient::RetryInfo, arg1: T::Boolean).returns(T::Boolean))) }
        attr_reader :should_retry

        sig do
          params(
            category: T.nilable(T::Array[String]),
            event_type: T.nilable(T::Array[String]),
            actor_id: T.nilable(String),
            user_id: T.nilable(String),
            client_id: T.nilable(String),
            session_id: T.nilable(String),
            flow_id: T.nilable(String),
            correlation_id: T.nilable(String),
            request_id: T.nilable(String),
            fingerprint: T.nilable(String),
            entity_type: T.nilable(String),
            entity_id: T.nilable(String),
            team_id: T.nilable(String),
            operation_id: T.nilable(T::Array[String]),
            status_class: T.nilable(T::Array[String]),
            created_after: T.nilable(Time),
            created_before: T.nilable(Time),
            order: T.nilable(String),
            page_token: T.nilable(String),
            limit: T.nilable(Integer),
            timeout: T.nilable(Numeric),
            headers: T.nilable(T::Hash[String, String]),
            max_retries: T.nilable(Integer),
            raw_query: T.nilable(String),
            raw_body: T.nilable(T::Hash[String, T.untyped]),
            omit_headers: T.nilable(T::Array[String]),
            request_url: T.nilable(String),
            should_retry: T.nilable(T.proc.params(arg0: ::ZitadelClient::RetryInfo, arg1: T::Boolean).returns(T::Boolean))
          ).void
        end
        def initialize(category: T.unsafe(nil), event_type: T.unsafe(nil), actor_id: T.unsafe(nil), user_id: T.unsafe(nil), client_id: T.unsafe(nil), session_id: T.unsafe(nil), flow_id: T.unsafe(nil), correlation_id: T.unsafe(nil), request_id: T.unsafe(nil), fingerprint: T.unsafe(nil), entity_type: T.unsafe(nil), entity_id: T.unsafe(nil), team_id: T.unsafe(nil), operation_id: T.unsafe(nil), status_class: T.unsafe(nil), created_after: T.unsafe(nil), created_before: T.unsafe(nil), order: T.unsafe(nil), page_token: T.unsafe(nil), limit: T.unsafe(nil), timeout: T.unsafe(nil), headers: T.unsafe(nil), max_retries: T.unsafe(nil), raw_query: T.unsafe(nil), raw_body: T.unsafe(nil), omit_headers: T.unsafe(nil), request_url: T.unsafe(nil), should_retry: T.unsafe(nil)); end

        sig { params(kwargs: T.untyped).returns(ListPlatformEventsOptions) }
        def copy_with(**kwargs); end
      end
    end
  end
end
