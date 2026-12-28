# typed: true

module ZitadelClient::Models
  module InlineObject10
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserNotFound)) }
    def self.as_user_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_not_found_variant?(arg0); end

    sig { params(arg0: UserNotFound).returns(UserNotFound) }
    def self.from_user_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserPasskeyNotFound)) }
    def self.as_user_passkey_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_passkey_not_found_variant?(arg0); end

    sig { params(arg0: UserPasskeyNotFound).returns(UserPasskeyNotFound) }
    def self.from_user_passkey_not_found(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
