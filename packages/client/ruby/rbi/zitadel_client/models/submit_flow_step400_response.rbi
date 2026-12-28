# typed: true

module ZitadelClient::Models
  module SubmitFlowStep400Response
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowResponse)) }
    def self.as_flow_response(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flow_response_variant?(arg0); end

    sig { params(arg0: FlowResponse).returns(FlowResponse) }
    def self.from_flow_response(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ErrorDetails)) }
    def self.as_error_details(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.error_details_variant?(arg0); end

    sig { params(arg0: ErrorDetails).returns(ErrorDetails) }
    def self.from_error_details(arg0); end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
