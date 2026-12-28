# typed: true

module ZitadelClient::Models
  class ApplicationClient < Dry::Struct
    class TypeEnum
      CONFIDENTIAL = T.let(T.unsafe(nil), String)
      VALUES = T.let(T.unsafe(nil), T::Array[String])

      sig { returns(T::Array[String]) }
      def self.all_vars; end

      sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
      def self.validate!(arg0); end
    end

    class GrantTypesEnum
      AUTHORIZATION_CODE = T.let(T.unsafe(nil), String)
      REFRESH_TOKEN = T.let(T.unsafe(nil), String)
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

    sig { params(kwargs: T.untyped).returns(ApplicationClient) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :slug

    sig { returns(T.nilable(String)) }
    attr_reader :name

    sig { returns(T.nilable(String)) }
    attr_reader :client_id

    sig { returns(String) }
    attr_reader :type

    sig { returns(T::Set[String]) }
    attr_reader :grant_types

    sig { returns(T.nilable(T::Set[String])) }
    attr_reader :redirect_uris

    sig { returns(T.nilable(String)) }
    attr_reader :secret

    sig { returns(T.nilable(T::Boolean)) }
    attr_reader :first_party
  end
end
