# typed: true

module ZitadelClient::Models
  class TeamMembership < Dry::Struct
    class StatusEnum
      PENDING = T.let(T.unsafe(nil), String)
      ACTIVE = T.let(T.unsafe(nil), String)
      INACTIVE = T.let(T.unsafe(nil), String)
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

    sig { params(kwargs: T.untyped).returns(TeamMembership) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :team_id

    sig { returns(String) }
    attr_reader :user_id

    sig { returns(String) }
    attr_reader :status

    sig { returns(Time) }
    attr_reader :created_at

    sig { returns(Time) }
    attr_reader :updated_at
  end
end
