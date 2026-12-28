# typed: true

module ZitadelClient::Models
  class DelegationFilterField
    USER_ID = T.let(T.unsafe(nil), String)
    CLIENT_ID = T.let(T.unsafe(nil), String)
    CONNECTION_ID = T.let(T.unsafe(nil), String)
    RESOURCE = T.let(T.unsafe(nil), String)
    TYPE = T.let(T.unsafe(nil), String)
    ISSUER = T.let(T.unsafe(nil), String)
    ACTIVE = T.let(T.unsafe(nil), String)
    CREATED_AT = T.let(T.unsafe(nil), String)
    EXPIRES_AT = T.let(T.unsafe(nil), String)
    VALUES = T.let(T.unsafe(nil), T::Array[String])

    sig { returns(T::Array[String]) }
    def self.all_vars; end

    sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
    def self.validate!(arg0); end
  end
end
