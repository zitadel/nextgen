# typed: true

module ZitadelClient::Models
  class BrandingTypography < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(BrandingTypography) }
    def with(**kwargs); end

    sig { returns(T.nilable(String)) }
    attr_reader :font_family

    sig { returns(T.nilable(String)) }
    attr_reader :font_url

    sig { returns(T.nilable(BigDecimal)) }
    attr_reader :scale
  end
end
