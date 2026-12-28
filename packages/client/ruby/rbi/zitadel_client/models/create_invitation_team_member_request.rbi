# typed: true

module ZitadelClient::Models
  class CreateInvitationTeamMemberRequest < Dry::Struct
    class TypeEnum
      TEAM_MEMBER = T.let(T.unsafe(nil), String)
      VALUES = T.let(T.unsafe(nil), T::Array[String])

      sig { returns(T::Array[String]) }
      def self.all_vars; end

      sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
      def self.validate!(arg0); end
    end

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

    sig { params(kwargs: T.untyped).returns(CreateInvitationTeamMemberRequest) }
    def with(**kwargs); end

    sig { returns(T.nilable(InvitationMetadata)) }
    attr_reader :metadata

    sig { returns(T.nilable(String)) }
    attr_reader :replaces_invitation_id

    sig { returns(String) }
    attr_reader :type

    sig { returns(InvitationTeamMemberPayload) }
    attr_reader :team_member
  end
end
