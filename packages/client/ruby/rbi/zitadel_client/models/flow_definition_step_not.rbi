# typed: true

module ZitadelClient::Models
  module FlowDefinitionStepNot
    class Composite
      sig { returns(T::Array[T.untyped]) }
      attr_reader :anyof_matched_instances

      sig { params(arg0: T::Array[T.untyped]).void }
      def initialize(arg0); end

      sig { params(arg0: Symbol, args: T.untyped, blk: T.untyped).returns(T.untyped) }
      def method_missing(arg0, *args, &blk); end

      sig { params(arg0: T.untyped).returns(T::Boolean) }
      def ==(arg0); end

      sig { params(arg0: T.untyped).returns(T::Boolean) }
      def eql?(arg0); end

      sig { returns(Integer) }
      def hash; end
    end

    sig { returns(T::Array[Symbol]) }
    def self.openapi_any_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.actual_instance(arg0); end

    sig { params(arg0: T.untyped).returns(T::Array[T.untyped]) }
    def self.matched_instances(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowDefinitionStepNotAnyOf)) }
    def self.as_flow_definition_step_not_any_of(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flow_definition_step_not_any_of_variant?(arg0); end

    sig { params(arg0: FlowDefinitionStepNotAnyOf).returns(FlowDefinitionStepNotAnyOf) }
    def self.from_flow_definition_step_not_any_of(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowDefinitionStepNotAnyOf1)) }
    def self.as_flow_definition_step_not_any_of1(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flow_definition_step_not_any_of1_variant?(arg0); end

    sig { params(arg0: FlowDefinitionStepNotAnyOf1).returns(FlowDefinitionStepNotAnyOf1) }
    def self.from_flow_definition_step_not_any_of1(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowDefinitionStepNotAnyOf2)) }
    def self.as_flow_definition_step_not_any_of2(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flow_definition_step_not_any_of2_variant?(arg0); end

    sig { params(arg0: FlowDefinitionStepNotAnyOf2).returns(FlowDefinitionStepNotAnyOf2) }
    def self.from_flow_definition_step_not_any_of2(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowDefinitionStepNotAnyOf3)) }
    def self.as_flow_definition_step_not_any_of3(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flow_definition_step_not_any_of3_variant?(arg0); end

    sig { params(arg0: FlowDefinitionStepNotAnyOf3).returns(FlowDefinitionStepNotAnyOf3) }
    def self.from_flow_definition_step_not_any_of3(arg0); end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
