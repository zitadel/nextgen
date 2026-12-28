# typed: true

module ZitadelClient::Models
  class FlowDefinitionStepTransitionsValue < Dry::Struct
    class ActionEnum
      SWITCH = T.let(T.unsafe(nil), String)
      PIVOT = T.let(T.unsafe(nil), String)
      VALUES = T.let(T.unsafe(nil), T::Array[String])

      sig { returns(T::Array[String]) }
      def self.all_vars; end

      sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
      def self.validate!(arg0); end
    end

    class PurposeEnum
      LOGIN = T.let(T.unsafe(nil), String)
      REGISTER = T.let(T.unsafe(nil), String)
      RECOVERY = T.let(T.unsafe(nil), String)
      PROFILING = T.let(T.unsafe(nil), String)
      REAUTH = T.let(T.unsafe(nil), String)
      LINK_ACCOUNT = T.let(T.unsafe(nil), String)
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

    sig { params(kwargs: T.untyped).returns(FlowDefinitionStepTransitionsValue) }
    def with(**kwargs); end

    sig { returns(T.nilable(String)) }
    attr_reader :target

    sig { returns(T.nilable(String)) }
    attr_reader :action

    sig { returns(T.nilable(String)) }
    attr_reader :purpose
  end
end
