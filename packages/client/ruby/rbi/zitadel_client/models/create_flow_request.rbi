# typed: true

module ZitadelClient::Models
  class CreateFlowRequest < Dry::Struct
    class PurposeEnum
      LOGIN = T.let(T.unsafe(nil), String)
      REGISTER = T.let(T.unsafe(nil), String)
      RECOVERY = T.let(T.unsafe(nil), String)
      PROFILING = T.let(T.unsafe(nil), String)
      REAUTH = T.let(T.unsafe(nil), String)
      LINK_ACCOUNT = T.let(T.unsafe(nil), String)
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

    sig { params(kwargs: T.untyped).returns(CreateFlowRequest) }
    def with(**kwargs); end

    sig { returns(String) }
    attr_reader :purpose

    sig { returns(T.nilable(String)) }
    attr_reader :flow_definition_name

    sig { returns(T.nilable(T::Boolean)) }
    attr_reader :dry_run

    sig { returns(T.nilable(String)) }
    attr_reader :schema_version

    sig { returns(T.nilable(String)) }
    attr_reader :challenge_nonce

    sig { returns(T.nilable(String)) }
    attr_reader :session_id

    sig { returns(T.nilable(::ZitadelClient::SecretString)) }
    attr_reader :session_token

    sig { returns(T.nilable(String)) }
    attr_reader :auth_request_id

    sig { returns(T.nilable(String)) }
    attr_reader :redirect_uri

    sig { returns(T.nilable(FlowHint)) }
    attr_reader :hint
  end
end
