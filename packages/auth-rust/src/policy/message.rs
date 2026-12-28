//! The parts of a JSON-RPC message that the endpoint decides on.

use std::fmt;

use serde::de::{DeserializeSeed, Deserializer, Error, MapAccess, SeqAccess, Visitor};
use serde_json::{Map, Value};

/// Members that the endpoint reads. Another spelling of them could be read by the server and not by
/// the endpoint.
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
const MAX_DEPTH: usize = 64;

/// The same text for every key that a decoder without case can take for another one, such as
/// U+017F for s.
pub(super) fn fold(text: &str) -> String {
    let only = |mut chars: std::char::ToUppercase| chars.next().filter(|_| chars.next().is_none());
    text.chars()
        .map(|c| {
            let upper = only(c.to_uppercase()).unwrap_or(c);
            let mut lower = upper.to_lowercase();
            lower.next().filter(|_| lower.next().is_none()).unwrap_or(c)
        })
        .collect()
}

/// A letter outside ASCII that folds to an ASCII letter.
fn lookalike(key: &str) -> bool {
    key.chars()
        .any(|c| !c.is_ascii() && fold(c.encode_utf8(&mut [0; 4])).is_ascii())
}

/// The largest integer that every reader understands the same way.
const EXACT: u128 = 1 << 53;

/// The value of an unsigned number as its significant digits and power of ten.
fn decimal(text: &str) -> (String, i64) {
    let lower = text.to_ascii_lowercase();
    let (mantissa, power) = lower.split_once('e').unwrap_or((&lower, "0"));
    let (whole, fraction) = mantissa.split_once('.').unwrap_or((mantissa, ""));
    let joined = format!("{whole}{fraction}");
    let digits = joined.trim_start_matches('0');
    let significant = digits.trim_end_matches('0');
    if significant.is_empty() {
        return (String::new(), 0);
    }
    let dropped = digits.len() - significant.len();
    let exponent = power.parse::<i64>().unwrap_or_default();
    let shift = i64::try_from(dropped).unwrap_or_default()
        - i64::try_from(fraction.len()).unwrap_or_default();
    (significant.to_owned(), exponent.saturating_add(shift))
}

/// True when a number with a fraction or an exponent is read as another whole number.
fn loses_fraction(text: &str) -> bool {
    text.parse::<f64>().is_ok_and(|value| {
        !value.is_finite()
            || (value.fract() == 0.0 && decimal(text) != decimal(&format!("{value:e}")))
    })
}

/// True when a number in the arguments has digits that a reader of numbers loses. It reads
/// the text, which is valid JSON, because a decoded number no longer says how it was written.
fn loses_digits(data: &[u8]) -> bool {
    // For each open object or list, whether its current member is `arguments`.
    let mut open: Vec<bool> = Vec::new();
    let mut at = 0;
    while let Some(&byte) = data.get(at) {
        let mut end = at + 1;
        match byte {
            b'{' | b'[' => open.push(false),
            b'}' | b']' => {
                open.pop();
            }
            b'"' => {
                while let Some(&next) = data.get(end) {
                    end += if next == b'\\' { 2 } else { 1 };
                    if next == b'"' {
                        break;
                    }
                }
                let after = data.get(end..).unwrap_or_default().trim_ascii_start();
                if after.starts_with(b":")
                    && let Some(current) = open.last_mut()
                {
                    let key = data.get(at..end).map(serde_json::from_slice::<String>);
                    *current = matches!(key, Some(Ok(key)) if key == "arguments");
                }
            }
            b'-' | b'0'..=b'9' => {
                while data
                    .get(end)
                    .is_some_and(|b| b.is_ascii_digit() || b"+-.eE".contains(b))
                {
                    end += 1;
                }
                let number = data.get(at..end).unwrap_or_default();
                let digits = number.strip_prefix(b"-").unwrap_or(number);
                let exact = std::str::from_utf8(digits)
                    .ok()
                    .and_then(|d| d.parse::<u128>().ok())
                    .is_some_and(|n| n <= EXACT);
                let lossy = if digits.iter().all(u8::is_ascii_digit) {
                    !exact
                } else {
                    std::str::from_utf8(digits).is_ok_and(loses_fraction)
                };
                if lossy && open.contains(&true) {
                    return true;
                }
            }
            _ => {}
        }
        at = end;
    }
    false
}

/// One message. A message without a method is a response.
#[derive(Debug, Clone, Default)]
pub(super) struct Message {
    pub(super) method: String,
    pub(super) id: Option<Value>,
    pub(super) params: Map<String, Value>,
    /// The tool or prompt name. For a completion, the one of `ref`.
    pub(super) name: String,
    /// The resource URI. For a completion, the one of `ref`.
    pub(super) uri: String,
    /// The type of the `ref` of a completion.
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
        if self.depth >= MAX_DEPTH {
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
        if self.depth >= MAX_DEPTH {
            return Err(A::Error::custom("too deep"));
        }
        let mut seen = std::collections::HashSet::new();
        while let Some(key) = entries.next_key::<String>()? {
            let folded = fold(&key);
            let disguised = self.protected && key != folded && KNOWN.contains(&folded.as_str());
            if disguised || lookalike(&key) || !seen.insert(folded) {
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
    if loses_digits(data) {
        return None;
    }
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
    // Only a completion names its entry in `ref`. In any other method a server does not read it,
    // so the endpoint must not read it either.
    let reference = (method == "completion/complete")
        .then(|| params.get("ref"))
        .flatten();
    match reference {
        None | Some(Value::Null) => {}
        Some(Value::Object(reference)) => {
            ref_type = text(reference, "type")?;
            name = text(reference, "name")?;
            uri = text(reference, "uri")?;
        }
        Some(_) => return None,
    }
    // A broken escape is replaced differently by different decoders.
    if name.contains('\u{fffd}') || uri.contains('\u{fffd}') {
        return None;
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
#[path = "message_test.rs"]
mod tests;

/// The entry of the fuzz target of the JSON-RPC reader.
#[cfg(fuzzing)]
pub fn fuzz_json_rpc(data: &[u8]) {
    let _ = parse(data);
}
