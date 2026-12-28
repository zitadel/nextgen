# typed: true

module ZitadelClient::Models
  class PasswordSetEvaluateRequest < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(PasswordSetEvaluateRequest) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :policy

    sig { returns(PasswordSetConfig) }
    attr_reader :config

    sig { returns(PasswordSetEvaluateInput) }
    attr_reader :input

    sig { returns(T.nilable(PasswordSetEvaluateFacts)) }
    attr_reader :facts
  end
end
