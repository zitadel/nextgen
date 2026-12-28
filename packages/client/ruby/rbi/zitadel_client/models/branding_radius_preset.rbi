# typed: true

module ZitadelClient::Models
  class BrandingRadiusPreset
    NONE = T.let(T.unsafe(nil), String)
    SM = T.let(T.unsafe(nil), String)
    MD = T.let(T.unsafe(nil), String)
    LG = T.let(T.unsafe(nil), String)
    FULL = T.let(T.unsafe(nil), String)
    VALUES = T.let(T.unsafe(nil), T::Array[String])

    sig { returns(T::Array[String]) }
    def self.all_vars; end

    sig { params(arg0: T.nilable(String)).returns(T.nilable(String)) }
    def self.validate!(arg0); end
  end
end
