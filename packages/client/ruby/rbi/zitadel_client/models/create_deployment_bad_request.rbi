# typed: true

module ZitadelClient::Models
  module CreateDeploymentBadRequest
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(DepInvalid)) }
    def self.as_dep_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.dep_invalid_variant?(arg0); end

    sig { params(arg0: DepInvalid).returns(DepInvalid) }
    def self.from_dep_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(DeploymentVariablesMissing)) }
    def self.as_deployment_variables_missing(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.deployment_variables_missing_variant?(arg0); end

    sig { params(arg0: DeploymentVariablesMissing).returns(DeploymentVariablesMissing) }
    def self.from_deployment_variables_missing(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(DeploymentVariablesNotSecret)) }
    def self.as_deployment_variables_not_secret(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.deployment_variables_not_secret_variant?(arg0); end

    sig { params(arg0: DeploymentVariablesNotSecret).returns(DeploymentVariablesNotSecret) }
    def self.from_deployment_variables_not_secret(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ReqInvalid)) }
    def self.as_req_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.req_invalid_variant?(arg0); end

    sig { params(arg0: ReqInvalid).returns(ReqInvalid) }
    def self.from_req_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(EvtInvalid)) }
    def self.as_evt_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.evt_invalid_variant?(arg0); end

    sig { params(arg0: EvtInvalid).returns(EvtInvalid) }
    def self.from_evt_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(VarDocumentTooDeep)) }
    def self.as_var_document_too_deep(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.var_document_too_deep_variant?(arg0); end

    sig { params(arg0: VarDocumentTooDeep).returns(VarDocumentTooDeep) }
    def self.from_var_document_too_deep(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
