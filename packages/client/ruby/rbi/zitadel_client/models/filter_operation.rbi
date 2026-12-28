# typed: true

module ZitadelClient::Models
  class FilterOperation
    EQUALS = T.let(T.unsafe(nil), String)
    NOT_EQUALS = T.let(T.unsafe(nil), String)
    CONTAINS = T.let(T.unsafe(nil), String)
    NOT_CONTAINS = T.let(T.unsafe(nil), String)
    STARTS_WITH = T.let(T.unsafe(nil), String)
    LESS_THAN = T.let(T.unsafe(nil), String)
    LESS_THAN_OR_EQUAL = T.let(T.unsafe(nil), String)
    GREATER_THAN = T.let(T.unsafe(nil), String)
    GREATER_THAN_OR_EQUAL = T.let(T.unsafe(nil), String)
    VALUES = T.let(T.unsafe(nil), T::Array[String])

    sig { returns(T::Array[String]) }
    def self.all_vars; end

    sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
    def self.validate!(arg0); end
  end
end
