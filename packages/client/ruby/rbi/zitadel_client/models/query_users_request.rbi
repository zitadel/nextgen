# typed: true

module ZitadelClient::Models
  class QueryUsersRequest < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(QueryUsersRequest) }
    def with(**kwargs); end

    sig { returns(T.nilable(Integer)) }
    attr_reader :limit

    sig { returns(T.nilable(String)) }
    attr_reader :page_token

    sig { returns(T.nilable(T::Set[String])) }
    attr_reader :expand

    sig { returns(T.nilable(QueryUsersRequestSorting)) }
    attr_reader :sorting

    sig { returns(T.nilable(T::Array[QueryUsersRequestFilterInner])) }
    attr_reader :filter
  end
end
