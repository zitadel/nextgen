use super::*;
use serde_json::json;

mod cel_subset {
    use super::*;

    fn evaluate(expression: &str) -> Result<Option<Value>> {
        let token = json!({"sub": "ada", "act": {"sub": "bot"}});
        let params = json!({"arguments": {"id": "7", "n": 2.0}});
        ZitadelCelSubset.evaluate(expression, &token, &params)
    }

    #[test]
    fn a_claim() {
        assert_eq!(evaluate("token.sub").unwrap(), Some(json!("ada")));
    }

    #[test]
    fn a_nested_claim() {
        assert_eq!(evaluate("token.act.sub").unwrap(), Some(json!("bot")));
    }

    #[test]
    fn an_argument() {
        assert_eq!(evaluate("params.arguments.id").unwrap(), Some(json!("7")));
    }

    #[test]
    fn a_number_argument() {
        assert_eq!(evaluate("params.arguments.n").unwrap(), Some(json!(2.0)));
    }

    #[test]
    fn a_single_quoted_literal() {
        assert_eq!(evaluate("'x'").unwrap(), Some(json!("x")));
    }

    #[test]
    fn a_double_quoted_literal() {
        assert_eq!(evaluate("\"y\"").unwrap(), Some(json!("y")));
    }

    #[test]
    fn a_literal_with_a_space() {
        assert_eq!(evaluate("'x y'").unwrap(), Some(json!("x y")));
    }

    #[test]
    fn an_integer() {
        assert_eq!(evaluate("12").unwrap(), Some(json!(12)));
    }

    #[test]
    fn a_decimal() {
        assert_eq!(evaluate("1.5").unwrap(), Some(json!(1.5)));
    }

    #[test]
    fn a_boolean() {
        assert_eq!(evaluate("true").unwrap(), Some(json!(true)));
    }

    #[test]
    fn leaves_a_missing_optional_key_out() {
        assert_eq!(evaluate("token.?client_id").unwrap(), None);
    }

    #[test]
    fn refuses_a_missing_claim() {
        assert!(evaluate("token.client_id").is_err());
    }

    #[test]
    fn refuses_a_member_of_a_text() {
        assert!(evaluate("params.arguments.id.more").is_err());
    }

    #[test]
    fn refuses_a_function() {
        assert!(evaluate("size(token.sub)").is_err());
    }

    #[test]
    fn refuses_a_sum_with_a_text() {
        assert!(evaluate("token.sub + 'a'").is_err());
    }

    #[test]
    fn refuses_a_sum_with_a_number() {
        assert!(evaluate("token.sub + 1").is_err());
    }

    #[test]
    fn refuses_an_index() {
        assert!(evaluate("token.sub[0]").is_err());
    }

    #[test]
    fn refuses_a_numeric_member() {
        assert!(evaluate("token.1").is_err());
    }

    #[test]
    fn refuses_a_sum_of_literals() {
        assert!(evaluate("'a' + 'b'").is_err());
    }

    #[test]
    fn refuses_another_root() {
        assert!(evaluate("other.x").is_err());
    }

    #[test]
    fn refuses_the_claims_root() {
        assert!(evaluate("claims.sub").is_err());
    }

    #[test]
    fn refuses_a_bare_root() {
        assert!(evaluate("token").is_err());
    }

    #[test]
    fn refuses_nan() {
        assert!(evaluate("NaN").is_err());
    }

    #[test]
    fn refuses_lower_case_nan() {
        assert!(evaluate("nan").is_err());
    }

    #[test]
    fn refuses_infinity() {
        assert!(evaluate("inf").is_err());
    }

    #[test]
    fn refuses_a_macro() {
        assert!(evaluate("params.items.all(x, x)").is_err());
    }

    #[test]
    fn refuses_nothing() {
        assert!(evaluate("").is_err());
    }

    #[test]
    fn check_refuses_too() {
        assert!(ZitadelCelSubset.check("token.sub + 1").is_err());
    }
}
