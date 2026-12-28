# typed: true

module ZitadelClient::Models
  module VariableInput
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(VariableScalar)) }
    def self.as_variable_scalar(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.variable_scalar_variant?(arg0); end

    sig { params(arg0: VariableScalar).returns(VariableScalar) }
    def self.from_variable_scalar(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SecretVariableInput)) }
    def self.as_secret_variable_input(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.secret_variable_input_variant?(arg0); end

    sig { params(arg0: SecretVariableInput).returns(SecretVariableInput) }
    def self.from_secret_variable_input(arg0); end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
