# typed: true

module ZitadelClient::Models
  class QueryDelegationsRequest < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(QueryDelegationsRequest) }
    def with(**kwargs); end

    sig { returns(T.nilable(Integer)) }
    attr_reader :limit

    sig { returns(T.nilable(String)) }
    attr_reader :page_token

    sig { returns(T.nilable(QueryDelegationsRequestSorting)) }
    attr_reader :sorting

    sig { returns(T.nilable(T::Array[QueryDelegationsRequestFilterInner])) }
    attr_reader :filter
  end
end
