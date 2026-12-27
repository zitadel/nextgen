use crate::failure::{Result, ZitadelAuthError};
use serde_json::Value;

/// Fills the `$` expressions of a COAZ mapping. The expression comes without its `$`.
pub trait ZitadelExpressionEvaluator: Send + Sync {
    /// `None` when an optional selection finds no key.
    ///
    /// # Errors
    /// `config_invalid` for an expression that cannot be filled.
    fn evaluate(&self, expression: &str, token: &Value, params: &Value) -> Result<Option<Value>>;

    /// Refuses an expression before it is ever filled.
    ///
    /// # Errors
    /// `config_invalid` for an expression that the evaluator does not know.
    fn check(&self, expression: &str) -> Result<()> {
        let _ = expression;
        Ok(())
    }
}

/// The default evaluator: selection on `token` and `params`, optional selection with `.?`,
/// and literals. It is not full CEL.
#[derive(Debug, Clone, Copy, Default)]
pub struct ZitadelCelSubset;

enum Expression<'a> {
    Literal(Value),
    Selection {
        root: &'a str,
        steps: Vec<(bool, &'a str)>,
    },
}

fn unknown_expression() -> ZitadelAuthError {
    ZitadelAuthError::config_invalid("coaz expression")
}

fn literal(expression: &str) -> Option<Value> {
    match expression {
        "true" => return Some(Value::Bool(true)),
        "false" => return Some(Value::Bool(false)),
        "null" => return Some(Value::Null),
        _ => {}
    }
    for quote in ['\'', '"'] {
        if let Some(inner) = expression
            .strip_prefix(quote)
            .and_then(|r| r.strip_suffix(quote))
        {
            return (!inner.contains([quote, '\\'])).then(|| Value::String(inner.to_owned()));
        }
    }
    let numeric = expression
        .chars()
        .all(|c| c.is_ascii_digit() || matches!(c, '+' | '-' | '.' | 'e' | 'E'));
    if !numeric {
        return None;
    }
    if let Ok(whole) = expression.parse::<i64>() {
        return Some(Value::from(whole));
    }
    expression
        .parse::<f64>()
        .ok()
        .and_then(serde_json::Number::from_f64)
        .map(Value::Number)
}

fn parse(expression: &str) -> Result<Expression<'_>> {
    if let Some(value) = literal(expression) {
        return Ok(Expression::Literal(value));
    }
    let (root, mut rest) = expression
        .split_at_checked(expression.find('.').ok_or_else(unknown_expression)?)
        .ok_or_else(unknown_expression)?;
    if root != "token" && root != "params" {
        return Err(unknown_expression());
    }
    let mut steps = Vec::new();
    while let Some(after) = rest.strip_prefix('.') {
        let (optional, after) = after
            .strip_prefix('?')
            .map_or((false, after), |a| (true, a));
        let end = after
            .find(|c: char| !(c.is_ascii_alphanumeric() || c == '_'))
            .unwrap_or(after.len());
        let (name, next) = after.split_at_checked(end).ok_or_else(unknown_expression)?;
        if !name.starts_with(|c: char| c.is_ascii_alphabetic() || c == '_') {
            return Err(unknown_expression());
        }
        steps.push((optional, name));
        rest = next;
    }
    if !rest.is_empty() {
        return Err(unknown_expression());
    }
    Ok(Expression::Selection { root, steps })
}

impl ZitadelExpressionEvaluator for ZitadelCelSubset {
    fn check(&self, expression: &str) -> Result<()> {
        parse(expression).map(|_| ())
    }

    fn evaluate(&self, expression: &str, token: &Value, params: &Value) -> Result<Option<Value>> {
        let (root, steps) = match parse(expression)? {
            Expression::Literal(value) => return Ok(Some(value)),
            Expression::Selection { root, steps } => (root, steps),
        };
        let mut value = if root == "params" { params } else { token };
        for (optional, name) in steps {
            match value.get(name) {
                Some(next) => value = next,
                None if optional => return Ok(None),
                None => return Err(unknown_expression()),
            }
        }
        Ok(Some(value.clone()))
    }
}

#[cfg(test)]
#[path = "expression_test.rs"]
mod tests;
