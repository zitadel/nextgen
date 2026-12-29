use super::*;

mod parse {
    use super::*;

    #[test]
    fn a_message_is_read() {
        let m = parse(
        br#"{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","arguments":{"team_id":"a","Name":"data"}}}"#,
    )
    .unwrap();
        assert_eq!((m.method.as_str(), m.name.as_str()), ("tools/call", "x"));
        assert_eq!(m.arguments().unwrap()["team_id"], "a");
    }

    #[test]
    fn refuses_each_bad_message() {
        for bad in [
            r#"[{"method":"ping"}]"#,
            r#"{"method":"a","method":"b"}"#,
            r#"{"method":"ping","method":"tools/call"}"#,
            r#"{"method":"ping","Method":"tools/call"}"#,
            r#"{"Method":"tools/call"}"#,
            r#"{"method":"tools/call","params":{"Name":"x"}}"#,
            r#"{"method":"tools/call","params":{"name":"a","name":"b"}}"#,
            r#"{"method":"tools/call","params":{"name":"a","arguments":{"t":1,"t":2}}}"#,
            r#"{"method":1}"#,
            r#"{"method":"a","params":[]}"#,
            r#"{"method":"ping"} {}"#,
            "",
        ] {
            assert!(parse(bad.as_bytes()).is_none(), "{bad}");
        }
    }

    #[test]
    fn case_variant_keys_and_escaped_keys_are_refused() {
        for bad in [
            r#"{"params":{"NAME":"x"}}"#,
            r#"{"params":{"Arguments":{}}}"#,
            r#"{"params":{"arguments":{"\u017fize":1}}}"#,
        ] {
            assert!(parse(bad.as_bytes()).is_none(), "{bad}");
        }
    }

    #[test]
    fn sixty_five_levels_are_refused() {
        let body = "[".repeat(65) + &"]".repeat(65);
        assert!(parse(body.as_bytes()).is_none());
    }

    #[test]
    fn keeps_exact_argument_numbers() {
        let body = br#"{"params":{"arguments":{"n":[1.0,1e30,-1.5e30,0.0,0.30000000000000004]}}}"#;
        let message = parse(body).unwrap();
        let wanted: serde_json::Value =
            serde_json::from_str("[1.0,1e30,-1.5e30,0.0,0.30000000000000004]").unwrap();
        assert_eq!(message.arguments().unwrap()["n"], wanted);
    }

    #[test]
    fn refuses_a_string_that_never_ends() {
        let body = format!("\"{}", r#"\""#.repeat(100_000));
        let start = std::time::Instant::now();
        assert!(parse(body.as_bytes()).is_none());
        assert!(start.elapsed() < std::time::Duration::from_secs(1));
    }

    #[test]
    fn keeps_the_case_of_tool_arguments() {
        let message = parse(
            br#"{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","arguments":{"team_id":"a","Name":"data"}}}"#,
        )
        .unwrap();
        let arguments = message.arguments().unwrap();
        assert_eq!(arguments["team_id"], "a");
        assert_eq!(arguments["Name"], "data");
        assert_eq!(arguments.as_object().unwrap().len(), 2);
    }

    #[test]
    fn refuses_the_argument_number() {
        for number in [
            "9007199254740993.0",
            "1.00000000000000001",
            "1e-400",
            "1.5e-9223372036854775808",
        ] {
            let body = format!(r#"{{"params":{{"arguments":{{"n":{number}}}}}}}"#);
            assert!(parse(body.as_bytes()).is_none(), "{number}");
        }
    }

    #[test]
    fn deep_nesting_is_refused() {
        let deep = "[".repeat(200) + &"]".repeat(200);
        assert!(parse(format!(r#"{{"params":{{"a":{deep}}}}}"#).as_bytes()).is_none());
    }

    #[test]
    fn sixty_four_levels_are_the_limit() {
        // The message and its parameters are two of the levels.
        for (lists, read) in [(62, true), (63, false)] {
            let deep = "[".repeat(lists) + &"]".repeat(lists);
            let body = format!(r#"{{"params":{{"a":{deep}}}}}"#);
            assert_eq!(parse(body.as_bytes()).is_some(), read, "{lists}");
        }
    }
}

mod parse_agrees_with_the_server {
    use super::*;

    #[test]
    fn refuses_each_text() {
        let deep = "[".repeat(65) + &"]".repeat(65);
        for bad in [
            r#"{"a":1,"a":2}"#,
            r#"{"method":"x","Method":"y"}"#,
            r#"{"params":{"NAME":"x"}}"#,
            r#"{"params":{"arguments":{"Name":"a","name":"b"}}}"#,
            r#"{"params":{"arguments":{"\u017fize":1}}}"#,
            r#"{"params":{"Arguments":{}}}"#,
            deep.as_str(),
            "{",
        ] {
            assert!(parse(bad.as_bytes()).is_none(), "{bad}");
        }
    }

    #[test]
    fn a_name_is_read_from_where_the_method_takes_it() {
        for (body, want) in [
            (
                r#"{"method":"tools/call","params":{"name":"a","ref":{"name":"b"}}}"#,
                "a",
            ),
            (
                r#"{"method":"prompts/get","params":{"name":"a","ref":{"type":"ref/prompt","name":"b"}}}"#,
                "a",
            ),
            (
                r#"{"method":"completion/complete","params":{"ref":{"type":"ref/prompt","name":"b"}}}"#,
                "b",
            ),
        ] {
            assert_eq!(parse(body.as_bytes()).unwrap().name, want, "{body}");
        }
    }

    #[test]
    fn a_completion_keeps_the_type_of_its_ref() {
        let body =
        br#"{"method":"completion/complete","params":{"ref":{"type":"ref/prompt","name":"p"}}}"#;
        assert_eq!(parse(body).unwrap().ref_type, "ref/prompt");
    }

    #[test]
    fn a_ref_does_not_choose_the_entry() {
        for (method, params, name, uri) in [
            ("tools/call", r#""name":"wipe""#, "wipe", ""),
            ("prompts/get", r#""name":"secret""#, "secret", ""),
            (
                "resources/read",
                r#""uri":"doc://secret""#,
                "",
                "doc://secret",
            ),
            (
                "resources/subscribe",
                r#""uri":"doc://secret""#,
                "",
                "doc://secret",
            ),
        ] {
            let body = format!(
                r#"{{"method":"{method}","params":{{{params},"ref":{{"type":"x","name":"open","uri":"doc://public"}}}}}}"#
            );
            let m = parse(body.as_bytes()).unwrap();
            assert_eq!(
                (m.name.as_str(), m.uri.as_str(), m.ref_type.as_str()),
                (name, uri, ""),
                "{method}"
            );
        }
    }

    #[test]
    fn what_two_readers_can_read_differently_is_refused() {
        for bad in [
            "{\"method\":\"tools/call\",\"param\u{17f}\":{\"name\":\"x\"}}",
            "{\"method\":\"tools/call\",\"params\":{\"name\":\"x\",\"argument\u{17f}\":{}}}",
            "{\"method\":\"tools/call\",\"params\":{\"name\":\"x\",\"arguments\":{\"listId\":\"a\",\"li\u{17f}tId\":\"b\"}}}",
            "{\"method\":\"tools/call\",\"params\":{\"name\":\"x\",\"arguments\":{\"li\u{17f}tId\":\"b\"}}}",
            "{\"method\":\"tools/call\",\"params\":{\"name\":\"x\",\"arguments\":{\"to\u{212a}en\":\"b\"}}}",
            r#"{"method":"tools/call","params":{"name":"x","arguments":{"id":9007199254740993}}}"#,
            r#"{"method":"tools/call","params":{"name":"x","arguments":{"id":-9007199254740993}}}"#,
            r#"{"method":"tools/call","params":{"name":"x","arguments":{"id":99999999999999999999}}}"#,
            r#"{"method":"tools/call","params":{"name":"x","arguments":{"id":[-9223372036854775809]}}}"#,
            r#"{"method":"tools/call","params":{"name":"x","arguments":{"id":9007199254740993.0}}}"#,
            r#"{"method":"tools/call","params":{"name":"x","arguments":{"id":1.00000000000000001}}}"#,
            r#"{"method":"tools/call","params":{"name":"x","arguments":{"id":1e-400}}}"#,
            r#"{"method":"tools/call","params":{"name":"x","arguments":{"id":1.5e-9223372036854775808}}}"#,
            r#"{"method":"tools/call","params":{"name":"x\ud800"}}"#,
            "{\"method\":\"tools/call\",\"params\":{\"name\":\"x\u{fffd}\"}}",
        ] {
            assert!(parse(bad.as_bytes()).is_none(), "{bad}");
        }
    }

    #[test]
    fn refuses_the_fraction_that_loses_digits() {
        for number in [
            "1.0000000000000001",
            "0.1000000000000000000001",
            "1.5000000000000001e0",
        ] {
            let body = format!(r#"{{"params":{{"arguments":{{"n":{number}}}}}}}"#);
            assert!(parse(body.as_bytes()).is_none(), "{number}");
        }
    }

    #[test]
    fn refuses_a_number_that_loses_digits_outside_the_arguments() {
        let body = br#"{"params":{"_meta":{"id":9007199254740993}}}"#;
        assert!(parse(body).is_none());
    }

    #[test]
    fn refuses_a_task_id_that_is_a_number() {
        let body = br#"{"method":"tasks/get","params":{"taskId":1}}"#;
        assert!(parse(body).is_none());
    }

    #[test]
    fn keys_of_tool_arguments_are_data() {
        // Keys of tool arguments are data.
        let body = br#"{"method":"tools/call","params":{"name":"a","arguments":{"Name":9007199254740992,"x":1.5}}}"#;
        assert!(parse(body).is_some());
        let body = br#"{"method":"tools/call","params":{"name":"a","arguments":{"n":1e30,"s":"9007199254740993","f":[1.0,-1.5e30,0.0,0.30000000000000004]}}}"#;
        assert!(parse(body).is_some());
    }
}
