# typed: true

module ZitadelClient::Models
  class SchemaDocument < Dry::Struct
    class SchemaEnum
      HTTPS___JSON_SCHEMA_ORG_DRAFT_2020_12_SCHEMA = T.let(T.unsafe(nil), String)
      VALUES = T.let(T.unsafe(nil), T::Array[String])

      sig { returns(T::Array[String]) }
      def self.all_vars; end

      sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
      def self.validate!(arg0); end
    end

    class KindEnum
      USER_SCHEMA = T.let(T.unsafe(nil), String)
      VALUES = T.let(T.unsafe(nil), T::Array[String])

      sig { returns(T::Array[String]) }
      def self.all_vars; end

      sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
      def self.validate!(arg0); end
    end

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

    sig { params(kwargs: T.untyped).returns(SchemaDocument) }
    def with(**kwargs); end

    sig { returns(T.nilable(String)) }
    attr_reader :schema

    sig { returns(String) }
    attr_reader :object_type

    sig { returns(String) }
    attr_reader :kind

    sig { returns(String) }
    attr_reader :meta_schema

    sig { returns(AuthMethods) }
    attr_reader :x_auth_methods

    sig { returns(T.nilable(String)) }
    attr_reader :x_identifier

    sig { returns(T.nilable(T::Array[String])) }
    attr_reader :x_display

    sig { returns(T.nilable(T::Hash[String, UserProperty])) }
    attr_reader :properties
  end
end
