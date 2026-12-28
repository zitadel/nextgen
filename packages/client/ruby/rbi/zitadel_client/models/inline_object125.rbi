# typed: true

module ZitadelClient::Models
  module InlineObject125
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AppClientNotFound)) }
    def self.as_app_client_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.app_client_not_found_variant?(arg0); end

    sig { params(arg0: AppClientNotFound).returns(AppClientNotFound) }
    def self.from_app_client_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AppNotFound)) }
    def self.as_app_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.app_not_found_variant?(arg0); end

    sig { params(arg0: AppNotFound).returns(AppNotFound) }
    def self.from_app_not_found(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
