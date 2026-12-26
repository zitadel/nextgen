//! The server card (SEP-2127, a draft). It never lists tools, prompts or resources.

use std::collections::BTreeMap;

use serde::Serialize;

/// Describes a server before a client connects.
#[derive(Debug, Clone, Default, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct ZitadelServerCard {
    /// The name.
    pub name: String,
    /// The version.
    pub version: String,
    /// What the server does.
    pub description: String,
    /// A title for people.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub title: Option<String>,
    /// The website.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub website_url: Option<String>,
    /// The repository.
    #[serde(skip_serializing_if = "BTreeMap::is_empty")]
    pub repository: BTreeMap<String, String>,
    /// The icons.
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub icons: Vec<BTreeMap<String, String>>,
}

impl ZitadelServerCard {
    /// Name, version and description, which every card needs.
    #[must_use]
    pub fn new(
        name: impl Into<String>,
        version: impl Into<String>,
        description: impl Into<String>,
    ) -> Self {
        Self {
            name: name.into(),
            version: version.into(),
            description: description.into(),
            ..Self::default()
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_card_omits_what_is_empty() {
        let card = ZitadelServerCard::new("todos", "1.0.0", "Todo lists");
        assert_eq!(
            serde_json::to_value(&card).unwrap(),
            serde_json::json!({"name": "todos", "version": "1.0.0", "description": "Todo lists"})
        );
    }
}
