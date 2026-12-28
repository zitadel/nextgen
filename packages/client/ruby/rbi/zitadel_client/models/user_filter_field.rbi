# typed: true

module ZitadelClient::Models
  class UserFilterField
    CREATED_AT = T.let(T.unsafe(nil), String)
    ID = T.let(T.unsafe(nil), String)
    IDENTIFIER = T.let(T.unsafe(nil), String)
    SCHEMA = T.let(T.unsafe(nil), String)
    SCHEMA_OBJECT_TYPE = T.let(T.unsafe(nil), String)
    STATUS = T.let(T.unsafe(nil), String)
    TEAM_ID = T.let(T.unsafe(nil), String)
    LIFECYCLE_OWNER_TEAM_ID = T.let(T.unsafe(nil), String)
    VALUES = T.let(T.unsafe(nil), T::Array[String])

    sig { returns(T::Array[String]) }
    def self.all_vars; end

    sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
    def self.validate!(arg0); end
  end
end
