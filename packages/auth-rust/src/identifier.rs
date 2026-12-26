//! Typed identifiers, so that one kind of ID cannot be used where another is expected.

use std::fmt;
use std::str::FromStr;

use url::Url;

use crate::failure::{Result, ZitadelAuthError};

macro_rules! identifier {
    ($(#[$doc:meta])* $name:ident, $field:literal, $check:path) => {
        $(#[$doc])*
        #[derive(Debug, Clone, PartialEq, Eq, Hash, PartialOrd, Ord, serde::Serialize, serde::Deserialize)]
        #[serde(try_from = "String", into = "String")]
        pub struct $name(String);

        impl $name {
            /// The text exactly as it was written.
            pub fn as_str(&self) -> &str {
                &self.0
            }
        }

        impl FromStr for $name {
            type Err = ZitadelAuthError;

            fn from_str(value: &str) -> Result<Self> {
                $check(value, $field)?;
                Ok(Self(value.to_owned()))
            }
        }

        impl TryFrom<String> for $name {
            type Error = ZitadelAuthError;

            fn try_from(value: String) -> Result<Self> {
                $check(&value, $field)?;
                Ok(Self(value))
            }
        }

        impl From<$name> for String {
            fn from(value: $name) -> Self {
                value.0
            }
        }

        impl fmt::Display for $name {
            fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
                f.write_str(&self.0)
            }
        }
    };
}

fn text(value: &str, field: &'static str) -> Result<()> {
    if value.is_empty() || value.chars().any(char::is_control) {
        return Err(ZitadelAuthError::config_invalid(field));
    }
    Ok(())
}

fn scope(value: &str, field: &'static str) -> Result<()> {
    // RFC 6749 section 3.3: printable ASCII without space, quote and backslash.
    let valid = !value.is_empty()
        && value
            .bytes()
            .all(|b| (0x21..=0x7e).contains(&b) && b != b'"' && b != b'\\');
    if valid {
        Ok(())
    } else {
        Err(ZitadelAuthError::config_invalid(field))
    }
}

/// True for `localhost` and loopback addresses, where plain `http` is accepted.
pub(crate) fn is_loopback(url: &Url) -> bool {
    match url.host() {
        Some(url::Host::Domain(host)) => host == "localhost" || host.ends_with(".localhost"),
        Some(url::Host::Ipv4(ip)) => ip.is_loopback(),
        Some(url::Host::Ipv6(ip)) => ip.is_loopback(),
        None => false,
    }
}

/// Parses an absolute `https` address. `http` is accepted on loopback only.
pub(crate) fn secure_url(value: &str, field: &'static str) -> Result<Url> {
    let url = Url::parse(value).map_err(|_| ZitadelAuthError::config_invalid(field))?;
    let secure = url.scheme() == "https" || (url.scheme() == "http" && is_loopback(&url));
    if secure && url.host().is_some() && url.fragment().is_none() {
        Ok(url)
    } else {
        Err(ZitadelAuthError::config_invalid(field))
    }
}

fn issuer(value: &str, field: &'static str) -> Result<()> {
    if secure_url(value, field)?.query().is_some() {
        return Err(ZitadelAuthError::config_invalid(field));
    }
    Ok(())
}

fn resource(value: &str, field: &'static str) -> Result<()> {
    secure_url(value, field).map(|_| ())
}

macro_rules! unchecked_new {
    ($($name:ident),*) => {$(
        impl $name {
            /// The value as it is written. A value that the server does not know is refused there.
            pub fn new(value: impl Into<String>) -> Self {
                Self(value.into())
            }
        }
    )*};
}

identifier!(
    /// A value of the `aud` claim.
    ZitadelAudience,
    "audience",
    text
);
identifier!(
    /// The ID of an application.
    ZitadelClientId,
    "client_id",
    text
);
identifier!(
    /// The address of a login server, compared character for character.
    ZitadelIssuer,
    "issuer",
    issuer
);
identifier!(
    /// The `kid` of a key.
    ZitadelKeyId,
    "key_id",
    text
);
identifier!(
    /// The ID of a project.
    ZitadelProjectId,
    "project_id",
    text
);
identifier!(
    /// The public address of a protected API or MCP server.
    ZitadelResourceUrl,
    "address",
    resource
);
identifier!(
    /// The name of a role.
    ZitadelRole,
    "role",
    text
);
identifier!(
    /// An OAuth scope.
    ZitadelScope,
    "scope",
    scope
);
identifier!(
    /// The `sid` that the login server gives a session.
    ZitadelServerSessionId,
    "server_session_id",
    text
);
identifier!(
    /// The ID of a session of this application.
    ZitadelSessionId,
    "session_id",
    text
);
identifier!(
    /// The ID of a team, which ZITADEL v4 calls an organization.
    ZitadelTeamId,
    "team_id",
    text
);
identifier!(
    /// The ID of a user, the `sub` claim.
    ZitadelUserId,
    "user_id",
    text
);

identifier!(
    /// The ID of an identity provider.
    ZitadelIdpId,
    "idp_id",
    text
);

unchecked_new!(
    ZitadelAudience,
    ZitadelClientId,
    ZitadelIdpId,
    ZitadelProjectId,
    ZitadelRole,
    ZitadelScope,
    ZitadelTeamId,
    ZitadelUserId
);

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn issuer_keeps_the_written_text() {
        let issuer: ZitadelIssuer = "https://acme.zitadel.cloud".parse().unwrap();
        assert_eq!(issuer.as_str(), "https://acme.zitadel.cloud");
    }

    #[test]
    fn addresses_need_https_except_on_loopback() {
        assert!("http://localhost:8080".parse::<ZitadelIssuer>().is_ok());
        assert!("http://127.0.0.1/api".parse::<ZitadelResourceUrl>().is_ok());
        assert!("http://example.com".parse::<ZitadelIssuer>().is_err());
        assert!("https://example.com?a=1".parse::<ZitadelIssuer>().is_err());
        assert!("/orders".parse::<ZitadelResourceUrl>().is_err());
        assert!(
            "https://example.com/#x"
                .parse::<ZitadelResourceUrl>()
                .is_err()
        );
    }

    #[test]
    fn empty_and_spaced_values_are_refused() {
        assert!("".parse::<ZitadelUserId>().is_err());
        assert!("a b".parse::<ZitadelScope>().is_err());
        assert!(serde_json::from_str::<ZitadelRole>("\"\"").is_err());
        assert!("orders:read".parse::<ZitadelScope>().is_ok());
    }
}
