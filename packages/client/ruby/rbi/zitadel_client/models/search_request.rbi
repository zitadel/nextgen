# typed: true

module ZitadelClient::Models
  class SearchRequest < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(SearchRequest) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :query

    sig { returns(T::Set[String]) }
    attr_reader :types

    sig { returns(T.nilable(Integer)) }
    attr_reader :limit_per_type
  end
end
