# typed: true

module ZitadelClient::Models
  class InvitationLookupProjectMemberResponse < Dry::Struct
    class TypeEnum
      PROJECT_MEMBER = T.let(T.unsafe(nil), String)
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

    sig { params(kwargs: T.untyped).returns(InvitationLookupProjectMemberResponse) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :project_id

    sig { returns(String) }
    attr_reader :project_name

    sig { returns(T.nilable(String)) }
    attr_reader :created_by

    sig { returns(T.nilable(String)) }
    attr_reader :created_by_type

    sig { returns(T.nilable(UserRef)) }
    attr_reader :inviter

    sig { returns(Time) }
    attr_reader :expires_at

    sig { returns(String) }
    attr_reader :status

    sig { returns(String) }
    attr_reader :type

    sig { returns(InvitationProjectMemberPayload) }
    attr_reader :project_member

    sig { returns(T.nilable(InvitationLookupMembership)) }
    attr_reader :membership
  end
end
