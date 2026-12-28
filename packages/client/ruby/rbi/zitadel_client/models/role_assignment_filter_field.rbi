# typed: true

module ZitadelClient::Models
  class RoleAssignmentFilterField
    CREATED_AT = T.let(T.unsafe(nil), String)
    USER_ID = T.let(T.unsafe(nil), String)
    TEAM_ID = T.let(T.unsafe(nil), String)
    ROLE = T.let(T.unsafe(nil), String)
    EXPIRES_AT = T.let(T.unsafe(nil), String)
    VALUES = T.let(T.unsafe(nil), T::Array[String])

    sig { returns(T::Array[String]) }
    def self.all_vars; end

    sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
    def self.validate!(arg0); end
  end
end
