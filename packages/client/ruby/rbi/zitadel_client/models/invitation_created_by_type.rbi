# typed: true

module ZitadelClient::Models
  class InvitationCreatedByType
    HUMAN = T.let(T.unsafe(nil), String)
    SERVICE = T.let(T.unsafe(nil), String)
    SYSTEM = T.let(T.unsafe(nil), String)
    AGENT = T.let(T.unsafe(nil), String)
    VALUES = T.let(T.unsafe(nil), T::Array[String])

    sig { returns(T::Array[String]) }
    def self.all_vars; end

    sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
    def self.validate!(arg0); end
  end
end
