# typed: true

module ZitadelClient::Models
  module PublishSchemaRequest
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserSchema)) }
    def self.as_user_schema(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_schema_variant?(arg0); end

    sig { params(arg0: UserSchema).returns(UserSchema) }
    def self.from_user_schema(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SchemaUrl)) }
    def self.as_schema_url(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.schema_url_variant?(arg0); end

    sig { params(arg0: SchemaUrl).returns(SchemaUrl) }
    def self.from_schema_url(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
