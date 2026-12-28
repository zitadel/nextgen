# typed: true

module ZitadelClient::Models
  module CompleteProjectClaim403Response
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ClaimNoPersonalTeam)) }
    def self.as_claim_no_personal_team(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.claim_no_personal_team_variant?(arg0); end

    sig { params(arg0: ClaimNoPersonalTeam).returns(ClaimNoPersonalTeam) }
    def self.from_claim_no_personal_team(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ClaimPersonalTeamNotActive)) }
    def self.as_claim_personal_team_not_active(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.claim_personal_team_not_active_variant?(arg0); end

    sig { params(arg0: ClaimPersonalTeamNotActive).returns(ClaimPersonalTeamNotActive) }
    def self.from_claim_personal_team_not_active(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthCsrfInvalid)) }
    def self.as_auth_csrf_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_csrf_invalid_variant?(arg0); end

    sig { params(arg0: AuthCsrfInvalid).returns(AuthCsrfInvalid) }
    def self.from_auth_csrf_invalid(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
