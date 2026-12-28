# typed: true

module ZitadelClient
  module Api
    module Options
      # The response headers an operation declares, read in their declared
      # types; a header the response does not carry is nil. Instances are
      # frozen after construction, so only readers are exposed.
      class SubmitPlatformFlowStep400ResponseHeaders
        DECIMAL = T.let(T.unsafe(nil), Regexp)

        sig { returns(T.nilable(T::Array[String])) }
        attr_reader :set_cookie

        sig { returns(T.nilable(String)) }
        attr_reader :cache_control

        sig { params(set_cookie: T.nilable(T::Array[String]), cache_control: T.nilable(String)).void }
        def initialize(set_cookie: T.unsafe(nil), cache_control: T.unsafe(nil)); end

        sig do
          params(
            headers: T.any(ResponseHeaders, T::Hash[String, String])
          ).returns(SubmitPlatformFlowStep400ResponseHeaders)
        end
        def self.from_headers(headers); end
      end
    end
  end
end
