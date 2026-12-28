# typed: true

module ZitadelClient::Models
  class TeamRole < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(TeamRole) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :team_id

    sig { returns(String) }
    attr_reader :user_id

    sig { returns(String) }
    attr_reader :role

    sig { returns(String) }
    attr_reader :role_assignment_id

    sig { returns(Time) }
    attr_reader :created_at
  end
end
