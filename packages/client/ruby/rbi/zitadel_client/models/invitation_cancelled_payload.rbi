# typed: true

module ZitadelClient::Models
  module InvitationCancelledPayload
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(InvitationCancelledByAdministratorPayload)) }
    def self.as_invitation_cancelled_by_administrator_payload(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.invitation_cancelled_by_administrator_payload_variant?(arg0); end

    sig { params(arg0: InvitationCancelledByAdministratorPayload).returns(InvitationCancelledByAdministratorPayload) }
    def self.from_invitation_cancelled_by_administrator_payload(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(InvitationCancelledByReplacementPayload)) }
    def self.as_invitation_cancelled_by_replacement_payload(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.invitation_cancelled_by_replacement_payload_variant?(arg0); end

    sig { params(arg0: InvitationCancelledByReplacementPayload).returns(InvitationCancelledByReplacementPayload) }
    def self.from_invitation_cancelled_by_replacement_payload(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
