# typed: true

module ZitadelClient::Models
  class FlowStep < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(FlowStep) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :name

    sig { returns(T.nilable(StepTexts)) }
    attr_reader :texts

    sig { returns(T.nilable(String)) }
    attr_reader :purpose

    sig { returns(T.nilable(String)) }
    attr_reader :notice

    sig { returns(T.nilable(String)) }
    attr_reader :error

    sig { returns(T.nilable(String)) }
    attr_reader :complete

    sig { returns(T.nilable(String)) }
    attr_reader :redirect_url

    sig { returns(T::Array[Field]) }
    attr_reader :fields

    sig { returns(T.nilable(FlowStepIdentifier)) }
    attr_reader :identifier

    sig { returns(T::Array[FlowStepAction]) }
    attr_reader :actions

    sig { returns(T::Hash[String, RuntimeGate]) }
    attr_reader :gates

    sig { returns(T.nilable(T::Array[SsoProvider])) }
    attr_reader :sso_providers

    sig { returns(T.nilable(String)) }
    attr_reader :sso_hint

    sig { returns(T.nilable(FlowStepChallenge)) }
    attr_reader :challenge

    sig { returns(T.nilable(FlowStepConsent)) }
    attr_reader :consent
  end
end
