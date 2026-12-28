# typed: true

module ZitadelClient::Models
  module InlineObject155
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(EvtInvalid)) }
    def self.as_evt_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.evt_invalid_variant?(arg0); end

    sig { params(arg0: EvtInvalid).returns(EvtInvalid) }
    def self.from_evt_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(VarInvalidName)) }
    def self.as_var_invalid_name(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.var_invalid_name_variant?(arg0); end

    sig { params(arg0: VarInvalidName).returns(VarInvalidName) }
    def self.from_var_invalid_name(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(VarInvalidValue)) }
    def self.as_var_invalid_value(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.var_invalid_value_variant?(arg0); end

    sig { params(arg0: VarInvalidValue).returns(VarInvalidValue) }
    def self.from_var_invalid_value(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(VarNoProjectId)) }
    def self.as_var_no_project_id(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.var_no_project_id_variant?(arg0); end

    sig { params(arg0: VarNoProjectId).returns(VarNoProjectId) }
    def self.from_var_no_project_id(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ReqInvalid)) }
    def self.as_req_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.req_invalid_variant?(arg0); end

    sig { params(arg0: ReqInvalid).returns(ReqInvalid) }
    def self.from_req_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(VarLimitExceeded)) }
    def self.as_var_limit_exceeded(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.var_limit_exceeded_variant?(arg0); end

    sig { params(arg0: VarLimitExceeded).returns(VarLimitExceeded) }
    def self.from_var_limit_exceeded(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
