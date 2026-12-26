//! The parts of a JSON-RPC message that the gate decides on.

use std::fmt;

use serde::de::{DeserializeSeed, Deserializer, Error, MapAccess, SeqAccess, Visitor};
use serde_json::{Map, Value};

/// Members that the gate reads. Another spelling of them could be read by the server and not by
/// the gate.
const KNOWN: [&str; 11] = [
    "jsonrpc",
    "id",
    "method",
    "params",
    "name",
    "uri",
    "arguments",
    "ref",
    "type",
    "result",
    "error",
];
const MAX_DEPTH: usize = 100;

/// One message. A message without a method is a response.
#[derive(Debug, Clone, Default)]
pub(super) struct Message {
    pub(super) method: String,
    pub(super) id: Option<Value>,
    pub(super) params: Map<String, Value>,
    /// The tool or prompt name, also the one of `ref`.
    pub(super) name: String,
    /// The resource URI, also the one of `ref`.
    pub(super) uri: String,
    /// The type of `ref`.
    pub(super) ref_type: String,
}

impl Message {
    pub(super) fn arguments(&self) -> Option<&Map<String, Value>> {
        self.params.get("arguments").and_then(Value::as_object)
    }
}

/// Refuses repeated keys in any object, also in another letter case. It builds nothing.
struct Unambiguous {
    depth: usize,
    protected: bool,
}

impl<'de> DeserializeSeed<'de> for Unambiguous {
    type Value = ();

    fn deserialize<D: Deserializer<'de>>(self, deserializer: D) -> Result<(), D::Error> {
        deserializer.deserialize_any(self)
    }
}

impl<'de> Visitor<'de> for Unambiguous {
    type Value = ();

    fn expecting(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str("JSON")
    }

    fn visit_bool<E>(self, _: bool) -> Result<(), E> {
        Ok(())
    }
    fn visit_i64<E>(self, _: i64) -> Result<(), E> {
        Ok(())
    }
    fn visit_u64<E>(self, _: u64) -> Result<(), E> {
        Ok(())
    }
    fn visit_f64<E>(self, _: f64) -> Result<(), E> {
        Ok(())
    }
    fn visit_str<E>(self, _: &str) -> Result<(), E> {
        Ok(())
    }
    fn visit_unit<E>(self) -> Result<(), E> {
        Ok(())
    }

    fn visit_seq<A: SeqAccess<'de>>(self, mut items: A) -> Result<(), A::Error> {
        if self.depth > MAX_DEPTH {
            return Err(A::Error::custom("too deep"));
        }
        let next = || Unambiguous {
            depth: self.depth + 1,
            protected: self.protected,
        };
        while items.next_element_seed(next())?.is_some() {}
        Ok(())
    }

    fn visit_map<A: MapAccess<'de>>(self, mut entries: A) -> Result<(), A::Error> {
        if self.depth > MAX_DEPTH {
            return Err(A::Error::custom("too deep"));
        }
        let mut seen = std::collections::HashSet::new();
        while let Some(key) = entries.next_key::<String>()? {
            let folded = key.to_lowercase();
            let disguised = self.protected && key != folded && KNOWN.contains(&folded.as_str());
            if disguised || !seen.insert(folded) {
                return Err(A::Error::custom("ambiguous key"));
            }
            entries.next_value_seed(Unambiguous {
                depth: self.depth + 1,
                // The keys of tool arguments are data of the tool.
                protected: self.protected && key != "arguments",
            })?;
        }
        Ok(())
    }
}

fn text(object: &Map<String, Value>, key: &str) -> Option<String> {
    match object.get(key) {
        None => Some(String::new()),
        Some(value) => value.as_str().map(str::to_owned),
    }
}

/// Reads one message. Batches are not part of MCP. `None` when it is not exactly one.
pub(super) fn parse(data: &[u8]) -> Option<Message> {
    let mut check = serde_json::Deserializer::from_slice(data);
    Unambiguous {
        depth: 0,
        protected: true,
    }
    .deserialize(&mut check)
    .ok()?;
    check.end().ok()?;
    let Value::Object(mut top) = serde_json::from_slice(data).ok()? else {
        return None;
    };
    let method = text(&top, "method")?;
    let id = top.remove("id");
    let params = match top.remove("params") {
        None | Some(Value::Null) => Map::new(),
        Some(Value::Object(params)) => params,
        Some(_) => return None,
    };
    if params
        .get("arguments")
        .is_some_and(|a| !a.is_object() && !a.is_null())
    {
        return None;
    }
    let mut name = text(&params, "name")?;
    let mut uri = text(&params, "uri")?;
    let mut ref_type = String::new();
    match params.get("ref") {
        None | Some(Value::Null) => {}
        Some(Value::Object(reference)) => {
            ref_type = text(reference, "type")?;
            name = text(reference, "name")?;
            uri = text(reference, "uri")?;
        }
        Some(_) => return None,
    }
    Some(Message {
        method,
        id,
        params,
        name,
        uri,
        ref_type,
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_message_is_read() {
        let m = parse(br#"{"jsonrpc":"2.0","id":1,"method":"completion/complete","params":{"ref":{"type":"ref/prompt","name":"p"}}}"#)
            .unwrap();
        assert_eq!((m.name.as_str(), m.ref_type.as_str()), ("p", "ref/prompt"));
    }

    #[test]
    fn ambiguous_messages_and_batches_are_refused() {
        for bad in [
            r#"{"method":"a","method":"b"}"#,
            r#"{"method":"a","Method":"b"}"#,
            r#"{"Method":"tools/call"}"#,
            r#"{"method":"tools/call","params":{"name":"a","name":"b"}}"#,
            r#"{"method":"tools/call","params":{"Name":"a"}}"#,
            r#"[{"method":"ping"}]"#,
            r#"{"method":"ping"} {}"#,
            r#"{"method":1}"#,
            r#"{"method":"a","params":[]}"#,
        ] {
            assert!(parse(bad.as_bytes()).is_none(), "{bad}");
        }
        let deep = "[".repeat(200) + &"]".repeat(200);
        assert!(parse(format!(r#"{{"params":{{"a":{deep}}}}}"#).as_bytes()).is_none());
        // Keys of tool arguments are data.
        assert!(
            parse(br#"{"method":"tools/call","params":{"name":"a","arguments":{"Name":1}}}"#)
                .is_some()
        );
    }
}
