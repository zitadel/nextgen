# typed: true

module ZitadelClient::Models
  class ReleasePointerKind
    SCHEMA = T.let(T.unsafe(nil), String)
    FLOW_DEFINITION = T.let(T.unsafe(nil), String)
    BRANDING = T.let(T.unsafe(nil), String)
    IDP = T.let(T.unsafe(nil), String)
    POLICY = T.let(T.unsafe(nil), String)
    OAUTH = T.let(T.unsafe(nil), String)
    APPLICATION = T.let(T.unsafe(nil), String)
    VALUES = T.let(T.unsafe(nil), T::Array[String])

    sig { returns(T::Array[String]) }
    def self.all_vars; end

    sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
    def self.validate!(arg0); end
  end
end
