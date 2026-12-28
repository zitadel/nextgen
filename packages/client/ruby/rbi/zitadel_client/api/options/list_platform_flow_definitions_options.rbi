# typed: true

module ZitadelClient
  module Api
    module Options
      # Required parameters have non-optional keyword arguments;
      # optional parameters default to nil.  The attr_reader types
      # are nullable only for optional parameters.  Instances are
      # frozen after construction, so only readers are exposed.
      class ListPlatformFlowDefinitionsOptions
        sig { returns(T.nilable(Integer)) }
        attr_reader :limit

        sig { returns(T.nilable(String)) }
        attr_reader :page_token

        sig { returns(T.nilable(String)) }
        attr_reader :purpose

        sig { returns(T.nilable(String)) }
        attr_reader :name

        sig { returns(T.nilable(String)) }
        attr_reader :revisions

        sig { returns(T.nilable(T::Array[Models::FlowDefinitionExpand])) }
        attr_reader :expand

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
            limit: T.nilable(Integer),
            page_token: T.nilable(String),
            purpose: T.nilable(String),
            name: T.nilable(String),
            revisions: T.nilable(String),
            expand: T.nilable(T::Array[Models::FlowDefinitionExpand]),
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
        def initialize(limit: T.unsafe(nil), page_token: T.unsafe(nil), purpose: T.unsafe(nil), name: T.unsafe(nil), revisions: T.unsafe(nil), expand: T.unsafe(nil), timeout: T.unsafe(nil), headers: T.unsafe(nil), max_retries: T.unsafe(nil), raw_query: T.unsafe(nil), raw_body: T.unsafe(nil), omit_headers: T.unsafe(nil), request_url: T.unsafe(nil), should_retry: T.unsafe(nil)); end

        sig { params(kwargs: T.untyped).returns(ListPlatformFlowDefinitionsOptions) }
        def copy_with(**kwargs); end
      end
    end
  end
end
