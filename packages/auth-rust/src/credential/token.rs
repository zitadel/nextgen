use crate::failure::{Result, ZitadelAuthError};

macro_rules! opaque {
    ($(#[$doc:meta])* $name:ident) => {
        $(#[$doc])*
        #[derive(Clone, serde::Deserialize)]
        #[serde(transparent)]
        pub struct $name(pub(super) String);

        impl $name {
            /// Wraps the value.
            pub fn new(value: impl Into<String>) -> Self {
                Self(value.into())
            }

            /// The value itself. Use it only where the value must leave the library.
            pub fn reveal(&self) -> &str {
                &self.0
            }
        }

        /// Refuses an empty value, which `new` cannot.
        impl std::str::FromStr for $name {
            type Err = ZitadelAuthError;

            fn from_str(value: &str) -> Result<Self> {
                if value.is_empty() {
                    return Err(ZitadelAuthError::config_invalid("secret"));
                }
                Ok(Self::new(value))
            }
        }

        /// Writes a marker and never the value.
        impl serde::Serialize for $name {
            fn serialize<S: serde::Serializer>(
                &self,
                serializer: S,
            ) -> std::result::Result<S::Ok, S::Error> {
                serializer.serialize_str("[redacted]")
            }
        }

        impl std::fmt::Debug for $name {
            fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
                f.write_str(concat!(stringify!($name), "(…)"))
            }
        }

        impl Drop for $name {
            fn drop(&mut self) {
                zeroize::Zeroize::zeroize(&mut self.0);
            }
        }
    };
}

opaque!(
    /// A secret of the application, such as a client secret or a cookie key.
    ZitadelSecret
);

opaque!(
    /// An access token.
    ZitadelAccessToken
);

opaque!(
    /// An ID token.
    ZitadelIdToken
);

opaque!(
    /// A refresh token.
    ZitadelRefreshToken
);

#[cfg(test)]
#[path = "token_test.rs"]
mod tests;
