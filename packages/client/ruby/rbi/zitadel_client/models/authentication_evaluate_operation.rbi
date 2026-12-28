# typed: true

module ZitadelClient::Models
  class AuthenticationEvaluateOperation
    AUTH_ATTEMPT_HAND_OFF = T.let(T.unsafe(nil), String)
    TOKEN_REFRESH = T.let(T.unsafe(nil), String)
    SESSION_READ = T.let(T.unsafe(nil), String)
    VALUES = T.let(T.unsafe(nil), T::Array[String])

    sig { returns(T::Array[String]) }
    def self.all_vars; end

    sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
    def self.validate!(arg0); end
  end
end
