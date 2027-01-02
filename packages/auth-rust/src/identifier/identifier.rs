use crate::failure::{Result, ZitadelAuthError};
use std::fmt;
use std::str::FromStr;
use url::Url;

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

/// True for `localhost`, `127.0.0.1` and `[::1]`, where plain `http` is accepted.
pub(crate) fn is_loopback(url: &Url) -> bool {
    match url.host() {
        Some(url::Host::Domain(host)) => host == "localhost",
        Some(url::Host::Ipv4(ip)) => ip == std::net::Ipv4Addr::LOCALHOST,
        Some(url::Host::Ipv6(ip)) => ip == std::net::Ipv6Addr::LOCALHOST,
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

/// An address of a login server or an API, which is published and so holds no user name or password.
fn public_url(value: &str, field: &'static str) -> Result<Url> {
    let url = secure_url(value, field)?;
    let authority = value
        .split_once("//")
        .and_then(|(_, rest)| rest.split(['/', '?', '#', '\\']).next());
    let user_info = !url.username().is_empty()
        || url.password().is_some()
        || authority.is_some_and(|a| a.contains('@'));
    if user_info {
        return Err(ZitadelAuthError::config_invalid(field));
    }
    Ok(url)
}

fn issuer(value: &str, field: &'static str) -> Result<()> {
    if public_url(value, field)?.query().is_some() {
        return Err(ZitadelAuthError::config_invalid(field));
    }
    Ok(())
}

fn resource(value: &str, field: &'static str) -> Result<()> {
    public_url(value, field).map(|_| ())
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

/// The public address of a protected API or MCP server. Its text is kept as written, except
/// that a default port (`:443` of `https`, `:80` of `http`) is taken out, as the Node library does.
#[derive(
    Debug, Clone, PartialEq, Eq, Hash, PartialOrd, Ord, serde::Serialize, serde::Deserialize,
)]
#[serde(try_from = "String", into = "String")]
pub struct ZitadelResourceUrl(String);

impl ZitadelResourceUrl {
    /// The text exactly as it is kept, without a default port.
    pub fn as_str(&self) -> &str {
        &self.0
    }
}

impl FromStr for ZitadelResourceUrl {
    type Err = ZitadelAuthError;

    fn from_str(value: &str) -> Result<Self> {
        resource(value, "address")?;
        Ok(Self(without_default_port(value)))
    }
}

impl TryFrom<String> for ZitadelResourceUrl {
    type Error = ZitadelAuthError;

    fn try_from(value: String) -> Result<Self> {
        value.parse()
    }
}

impl From<ZitadelResourceUrl> for String {
    fn from(value: ZitadelResourceUrl) -> Self {
        value.0
    }
}

impl fmt::Display for ZitadelResourceUrl {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(&self.0)
    }
}

/// Takes out a `:443` of `https` or a `:80` of `http` that directly follows the host.
fn without_default_port(value: &str) -> String {
    let lower = value.to_ascii_lowercase();
    for (scheme, port) in [("https://", ":443"), ("http://", ":80")] {
        if lower.starts_with(scheme) {
            let rest = &value[scheme.len()..];
            let end = rest.find(['/', '?', '#']).unwrap_or(rest.len());
            let (host, tail) = rest.split_at(end);
            return match host.strip_suffix(port) {
                Some(bare) => format!("{}{bare}{tail}", &value[..scheme.len()]),
                None => value.to_owned(),
            };
        }
    }
    value.to_owned()
}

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

impl ZitadelResourceUrl {
    /// The audience of the tokens of this resource, with the text as it is written.
    pub fn audience(&self) -> ZitadelAudience {
        ZitadelAudience::new(self.as_str())
    }
}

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
#[path = "identifier_test.rs"]
mod tests;
