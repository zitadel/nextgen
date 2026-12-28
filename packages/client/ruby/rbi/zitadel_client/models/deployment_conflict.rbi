# typed: true

module ZitadelClient::Models
  module DeploymentConflict
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(DeploymentGuardConflict)) }
    def self.as_deployment_guard_conflict(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.deployment_guard_conflict_variant?(arg0); end

    sig { params(arg0: DeploymentGuardConflict).returns(DeploymentGuardConflict) }
    def self.from_deployment_guard_conflict(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ReleaseRevokedConflict)) }
    def self.as_release_revoked_conflict(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.release_revoked_conflict_variant?(arg0); end

    sig { params(arg0: ReleaseRevokedConflict).returns(ReleaseRevokedConflict) }
    def self.from_release_revoked_conflict(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
