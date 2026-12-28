# typed: true

module ZitadelClient::Models
  class FlowDefinitionStep < Dry::Struct
    class OnSuccessEnum
      CREATE_USER = T.let(T.unsafe(nil), String)
      CREATE_USER_WITH_SSO = T.let(T.unsafe(nil), String)
      VALUES = T.let(T.unsafe(nil), T::Array[String])

      sig { returns(T::Array[String]) }
      def self.all_vars; end

      sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
      def self.validate!(arg0); end
    end

    class CompleteEnum
      REDIRECT = T.let(T.unsafe(nil), String)
      SHOW = T.let(T.unsafe(nil), String)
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

    sig { params(kwargs: T.untyped).returns(FlowDefinitionStep) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :name

    sig { returns(T.nilable(T::Set[String])) }
    attr_reader :fields

    sig { returns(T.nilable(T::Array[StepAction])) }
    attr_reader :actions

    sig { returns(T.nilable(T::Hash[String, Gate])) }
    attr_reader :gates

    sig { returns(T.nilable(T::Set[String])) }
    attr_reader :sso_providers

    sig { returns(T.nilable(String)) }
    attr_reader :on_success

    sig { returns(T.nilable(String)) }
    attr_reader :complete

    sig { returns(T.nilable(T::Hash[String, FlowDefinitionStepTransitionsValue])) }
    attr_reader :transitions
  end
end
