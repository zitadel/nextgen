# typed: true

module ZitadelClient::Models
  class UserMetadata < Dry::Struct
    class StatusEnum
      ACTIVE = T.let(T.unsafe(nil), String)
      SUSPENDED = T.let(T.unsafe(nil), String)
      DEACTIVATED = T.let(T.unsafe(nil), String)
      PENDING_PURGE = T.let(T.unsafe(nil), String)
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

    sig { params(kwargs: T.untyped).returns(UserMetadata) }
    def with(**kwargs); end

    sig { returns(Time) }
    attr_reader :created_at

    sig { returns(Time) }
    attr_reader :updated_at

    sig { returns(String) }
    attr_reader :status

    sig { returns(T.nilable(String)) }
    attr_reader :lifecycle_owner_team_id

    sig { returns(T.nilable(TeamResponse)) }
    attr_reader :lifecycle_owner_team
  end
end
