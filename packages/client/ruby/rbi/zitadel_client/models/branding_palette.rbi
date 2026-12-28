# typed: true

module ZitadelClient::Models
  class BrandingPalette < Dry::Struct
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

    sig { params(kwargs: T.untyped).returns(BrandingPalette) }
    def with(**kwargs); end

    sig { returns(T.nilable(String)) }
    attr_reader :primary

    sig { returns(T.nilable(String)) }
    attr_reader :on_primary

    sig { returns(T.nilable(String)) }
    attr_reader :background

    sig { returns(T.nilable(String)) }
    attr_reader :surface

    sig { returns(T.nilable(String)) }
    attr_reader :muted

    sig { returns(T.nilable(String)) }
    attr_reader :border

    sig { returns(T.nilable(String)) }
    attr_reader :text

    sig { returns(T.nilable(String)) }
    attr_reader :text_muted

    sig { returns(T.nilable(String)) }
    attr_reader :link

    sig { returns(T.nilable(String)) }
    attr_reader :success

    sig { returns(T.nilable(String)) }
    attr_reader :warning

    sig { returns(T.nilable(String)) }
    attr_reader :error
  end
end
