# typed: true

module ZitadelClient::Models
  class SearchResponse < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(SearchResponse) }
    def with(**kwargs); end

    sig { returns(T::Array[SearchResult]) }
    attr_reader :results

    sig { returns(T::Set[String]) }
    attr_reader :incomplete_types

    sig { returns(T::Boolean) }
    attr_reader :more_projects

    sig { returns(T::Set[String]) }
    attr_reader :searched_project_ids
  end
end
