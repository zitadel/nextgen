# typed: true

module ZitadelClient::Models
  class SignInResponse < Dry::Struct
    class StateEnum
      IN_PROGRESS = T.let(T.unsafe(nil), String)
      DONE = T.let(T.unsafe(nil), String)
      VALUES = T.let(T.unsafe(nil), T::Array[String])

      sig { returns(T::Array[String]) }
      def self.all_vars; end

      sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
      def self.validate!(arg0); end
    end

    ATTRIBUTE_MAP = T.let(T.unsafe(nil), T::Hash[Symbol, String])
    JSON_KEY_MAP = T.let(T.unsafe(nil), T::Hash[String, Symbol])
    OPENAPI_TYPES = T.let(T.unsafe(nil), T::Hash[Symbol, String])
    OPENAPI_FORMATS = T.let(T.unsafe(nil), T::Hash[Symbol, String])
    REQUIRED_NULLABLE = T.let(T.unsafe(nil), T::Hash[Symbol, T::Boolean])
    PASSWORD_ATTRIBUTES = T.let(T.unsafe(nil), T::Hash[Symbol, T::Boolean])

    sig { returns(String) }
    def inspect; end

    sig { returns(String) }
    def to_s; end

    sig { params(kwargs: T.untyped).returns(SignInResponse) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :attempt_id

    sig { returns(String) }
    attr_reader :state

    sig { returns(T::Array[SignInAction]) }
    attr_reader :actions

    sig { returns(T.nilable(SignUpCaptcha)) }
    attr_reader :captcha

    sig { returns(T.nilable(SessionResponse)) }
    attr_reader :session

    sig { returns(T.nilable(String)) }
    attr_reader :session_token

    sig { returns(Time) }
    attr_reader :expires_at
  end
end
