# typed: true

module ZitadelClient::Models
  class PolicyName
    AUTHENTICATION = T.let(T.unsafe(nil), String)
    CLIENT_ADMISSION = T.let(T.unsafe(nil), String)
    FACTOR_ENROLLMENT = T.let(T.unsafe(nil), String)
    PASSWORD = T.let(T.unsafe(nil), String)
    SIGN_UP = T.let(T.unsafe(nil), String)
    VALUES = T.let(T.unsafe(nil), T::Array[String])

    sig { returns(T::Array[String]) }
    def self.all_vars; end

    sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
    def self.validate!(arg0); end
  end
end
