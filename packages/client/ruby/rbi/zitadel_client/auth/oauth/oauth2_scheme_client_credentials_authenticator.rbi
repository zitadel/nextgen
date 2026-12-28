# typed: true

module ZitadelClient
  module Auth
    module OAuth
      class Oauth2SchemeClientCredentialsAuthenticator < OAuth2ClientCredentialsAuthenticator
        sig do
          params(
            host: String,
            client_id: T.nilable(String),
            client_secret: T.nilable(String),
            env: T.untyped
          ).void
        end
        def initialize(host, client_id = T.unsafe(nil), client_secret = T.unsafe(nil), env: T.unsafe(nil)); end
      end
    end
  end
end
