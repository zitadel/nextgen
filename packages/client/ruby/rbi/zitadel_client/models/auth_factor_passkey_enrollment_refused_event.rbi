# typed: true

module ZitadelClient::Models
  class AuthFactorPasskeyEnrollmentRefusedEvent < Dry::Struct
    class EventTypeEnum
      AUTH_FACTOR_PASSKEY_ENROLLMENT_REFUSED = T.let(T.unsafe(nil), String)
      VALUES = T.let(T.unsafe(nil), T::Array[String])

      sig { returns(T::Array[String]) }
      def self.all_vars; end

      sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
      def self.validate!(arg0); end
    end

    class CategoryEnum
      REQUEST = T.let(T.unsafe(nil), String)
      AUTH = T.let(T.unsafe(nil), String)
      SESSION = T.let(T.unsafe(nil), String)
      ADMIN = T.let(T.unsafe(nil), String)
      ENTITY = T.let(T.unsafe(nil), String)
      SIGNAL = T.let(T.unsafe(nil), String)
      POLICY = T.let(T.unsafe(nil), String)
      AUTHZ = T.let(T.unsafe(nil), String)
      VALUES = T.let(T.unsafe(nil), T::Array[String])

      sig { returns(T::Array[String]) }
      def self.all_vars; end

      sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
      def self.validate!(arg0); end
    end

    class ActorTypeEnum
      HUMAN = T.let(T.unsafe(nil), String)
      SERVICE = T.let(T.unsafe(nil), String)
      SYSTEM = T.let(T.unsafe(nil), String)
      AGENT = T.let(T.unsafe(nil), String)
      VALUES = T.let(T.unsafe(nil), T::Array[String])

      sig { returns(T::Array[String]) }
      def self.all_vars; end

      sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
      def self.validate!(arg0); end
    end

    class DelegationTypeEnum
      DIRECT = T.let(T.unsafe(nil), String)
      DELEGATED = T.let(T.unsafe(nil), String)
      PAT_SHARED = T.let(T.unsafe(nil), String)
      EXCHANGED = T.let(T.unsafe(nil), String)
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

    sig { params(kwargs: T.untyped).returns(AuthFactorPasskeyEnrollmentRefusedEvent) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :id

    sig { returns(String) }
    attr_reader :project_id

    sig { returns(T.nilable(String)) }
    attr_reader :team_id

    sig { returns(String) }
    attr_reader :event_type

    sig { returns(String) }
    attr_reader :category

    sig { returns(Time) }
    attr_reader :occurred_at

    sig { returns(Time) }
    attr_reader :created_at

    sig { returns(T.nilable(String)) }
    attr_reader :actor_id

    sig { returns(T.nilable(String)) }
    attr_reader :actor_type

    sig { returns(T.nilable(String)) }
    attr_reader :entity_type

    sig { returns(T.nilable(String)) }
    attr_reader :entity_id

    sig { returns(T.nilable(String)) }
    attr_reader :user_id

    sig { returns(String) }
    attr_reader :client_id

    sig { returns(T.nilable(String)) }
    attr_reader :token_id

    sig { returns(T.nilable(String)) }
    attr_reader :delegation_type

    sig { returns(T.nilable(String)) }
    attr_reader :delegation_id

    sig { returns(T.nilable(String)) }
    attr_reader :grantor

    sig { returns(T.nilable(String)) }
    attr_reader :fingerprint

    sig { returns(T.nilable(String)) }
    attr_reader :request_id

    sig { returns(T.nilable(String)) }
    attr_reader :session_id

    sig { returns(T.nilable(String)) }
    attr_reader :flow_id

    sig { returns(T.nilable(String)) }
    attr_reader :correlation_id

    sig { returns(T.nilable(EventMetadata)) }
    attr_reader :metadata

    sig { returns(AuthFactorPasskeyEnrollmentRefusedPayload) }
    attr_reader :payload
  end
end
