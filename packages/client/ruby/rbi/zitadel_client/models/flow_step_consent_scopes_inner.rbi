# typed: true

module ZitadelClient::Models
  class FlowStepConsentScopesInner < Dry::Struct
    class AccessEnum
      READ = T.let(T.unsafe(nil), String)
      CHANGE = T.let(T.unsafe(nil), String)
      DELETE = T.let(T.unsafe(nil), String)
      OFFLINE = T.let(T.unsafe(nil), String)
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

    sig { params(kwargs: T.untyped).returns(FlowStepConsentScopesInner) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :name

    sig { returns(T.nilable(String)) }
    attr_reader :group

    sig { returns(String) }
    attr_reader :access

    sig { returns(T::Boolean) }
    attr_reader :selected

    sig { returns(String) }
    attr_reader :text_key
  end
end
