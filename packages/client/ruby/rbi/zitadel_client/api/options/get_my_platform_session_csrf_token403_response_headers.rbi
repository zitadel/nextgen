# typed: true

module ZitadelClient
  module Api
    module Options
      # The response headers an operation declares, read in their declared
      # types; a header the response does not carry is nil. Instances are
      # frozen after construction, so only readers are exposed.
      class GetMyPlatformSessionCsrfToken403ResponseHeaders
        DECIMAL = T.let(T.unsafe(nil), Regexp)

        sig { returns(T.nilable(String)) }
        attr_reader :cache_control

        sig { params(cache_control: T.nilable(String)).void }
        def initialize(cache_control: T.unsafe(nil)); end

        sig do
          params(
            headers: T.any(ResponseHeaders, T::Hash[String, String])
          ).returns(GetMyPlatformSessionCsrfToken403ResponseHeaders)
        end
        def self.from_headers(headers); end
      end
    end
  end
end
