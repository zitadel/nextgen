# typed: true

module ZitadelClient::Models
  class QueryRoleAssignmentsRequest < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(QueryRoleAssignmentsRequest) }
    def with(**kwargs); end

    sig { returns(T.nilable(Integer)) }
    attr_reader :limit

    sig { returns(T.nilable(String)) }
    attr_reader :page_token

    sig { returns(T.nilable(T::Set[String])) }
    attr_reader :expand

    sig { returns(T.nilable(QueryRoleAssignmentsRequestSorting)) }
    attr_reader :sorting

    sig { returns(T.nilable(T::Array[QueryRoleAssignmentsRequestFilterInner])) }
    attr_reader :filter
  end
end
