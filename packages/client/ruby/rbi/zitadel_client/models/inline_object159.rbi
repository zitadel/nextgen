# typed: true

module ZitadelClient::Models
  module InlineObject159
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(DepNotFound)) }
    def self.as_dep_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.dep_not_found_variant?(arg0); end

    sig { params(arg0: DepNotFound).returns(DepNotFound) }
    def self.from_dep_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(EnvProjectNotFound)) }
    def self.as_env_project_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.env_project_not_found_variant?(arg0); end

    sig { params(arg0: EnvProjectNotFound).returns(EnvProjectNotFound) }
    def self.from_env_project_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ProjNotFound)) }
    def self.as_proj_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.proj_not_found_variant?(arg0); end

    sig { params(arg0: ProjNotFound).returns(ProjNotFound) }
    def self.from_proj_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(RelNotFound)) }
    def self.as_rel_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.rel_not_found_variant?(arg0); end

    sig { params(arg0: RelNotFound).returns(RelNotFound) }
    def self.from_rel_not_found(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
