# typed: true

module ZitadelClient::Models
  module InlineObject7
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserAlreadyExists)) }
    def self.as_user_already_exists(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_already_exists_variant?(arg0); end

    sig { params(arg0: UserAlreadyExists).returns(UserAlreadyExists) }
    def self.from_user_already_exists(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserConflict)) }
    def self.as_user_conflict(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_conflict_variant?(arg0); end

    sig { params(arg0: UserConflict).returns(UserConflict) }
    def self.from_user_conflict(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
