# typed: true

module ZitadelClient
  module Api
    module Options
      # The response headers an operation declares, read in their declared
      # types; a header the response does not carry is nil. Instances are
      # frozen after construction, so only readers are exposed.
      class CompletePlatformUserPasskeyRegistration429ResponseHeaders
        DECIMAL = T.let(T.unsafe(nil), Regexp)

        sig { returns(T.nilable(Integer)) }
        attr_reader :retry_after

        sig { params(retry_after: T.nilable(Integer)).void }
        def initialize(retry_after: T.unsafe(nil)); end

        sig do
          params(
            headers: T.any(ResponseHeaders, T::Hash[String, String])
          ).returns(CompletePlatformUserPasskeyRegistration429ResponseHeaders)
        end
        def self.from_headers(headers); end
      end
    end
  end
end
