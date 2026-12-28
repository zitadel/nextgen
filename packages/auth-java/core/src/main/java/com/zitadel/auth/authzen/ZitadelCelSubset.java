package com.zitadel.auth.authzen;

import com.zitadel.auth.failure.ZitadelAuthException;
import java.util.Map;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** The CEL subset that the mappings use: constants and member paths of {@code $token} and {@code $params}. */
public final class ZitadelCelSubset implements ZitadelExpressionEvaluator {
    private static final Pattern QUOTED = Pattern.compile("^('[^'\\\\]*+'|\"[^\"\\\\]*+\")$");
    private static final Pattern NUMBER = Pattern.compile("^-?\\d++(\\.\\d++)?([eE][+-]?\\d++)?$");
    private static final Pattern PATH = Pattern.compile("^\\$(token|params)((?:\\.\\??[A-Za-z_][A-Za-z0-9_]*+)++)$");

    @Override
    public Found evaluate(String expression, Map<String, Object> token, Object params) {
        if (!expression.startsWith("$")) {
            return new Found(true, expression);
        }
        if (expression.startsWith("$$")) {
            return new Found(true, expression.substring(1));
        }
        String constant = expression.substring(1);
        switch (constant) {
            case "true":
                return new Found(true, true);
            case "false":
                return new Found(true, false);
            case "null":
                return new Found(true, null);
            default:
        }
        if (QUOTED.matcher(constant).matches()) {
            return new Found(true, constant.substring(1, constant.length() - 1));
        }
        if (NUMBER.matcher(constant).matches()) {
            return new Found(true, com.zitadel.auth.internal.Json.parse(constant.replaceFirst("^(-?)0+(?=\\d)", "$1")));
        }
        Matcher path = PATH.matcher(expression);
        if (!path.matches()) {
            throw ZitadelAuthException.config("expression");
        }
        Object value = path.group(1).equals("token") ? token : params;
        for (String step : path.group(2).substring(1).split("\\.")) {
            boolean optional = step.startsWith("?");
            String name = optional ? step.substring(1) : step;
            if (!(value instanceof Map<?, ?> map) || !map.containsKey(name)) {
                if (optional) {
                    return new Found(false, null);
                }
                throw ZitadelAuthException.config("expression");
            }
            value = map.get(name);
        }
        return new Found(true, value);
    }
}
