<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

/**
 * Tells whether a JSON-RPC message can be read in two ways. A parser takes one of two equal keys,
 * so the endpoint and the server could decide on different values.
 *
 * @internal
 */
final class StrictJson
{
    /** The members that the endpoint reads. Another spelling could be read by the server only. */
    private const array KNOWN = ['jsonrpc', 'id', 'method', 'params', 'name', 'uri', 'arguments', 'ref', 'type', 'result', 'error'];

    /**
     * False when an object repeats a key, also in another letter case, or spells a member of the
     * protocol in another case. The keys of tool arguments are data of the tool.
     *
     * @param string $json a text that `json_decode` accepts
     */
    public static function isUnambiguous(string $json): bool
    {
        if (preg_match_all('/"(?:[^"\\\\]++|\\\\.)*+"|-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?|[{}\[\]:]/s', $json, $matches) === false) {
            return false;
        }
        $tokens = $matches[0];
        /** @var list<array{seen: array<string, true>, protected: bool, sent: bool}> $open */
        $open = [];
        $protected = true;
        // Whether the value is in `params`, so the server reads it as it was sent.
        $sent = false;
        foreach ($tokens as $index => $token) {
            if ($token === '{' || $token === '[') {
                $open[] = ['seen' => [], 'protected' => $protected, 'sent' => $sent];
            } elseif ($token === '}' || $token === ']') {
                array_pop($open);
                $protected = array_last($open)['protected'] ?? true;
                $sent = array_last($open)['sent'] ?? false;
            } elseif (($tokens[$index + 1] ?? null) === ':') {
                $object = array_pop($open);
                $key = json_decode($token);
                if ($object === null || !is_string($key)) {
                    return false;
                }
                $folded = strtolower($key);
                // Letters that a reader without case takes for ASCII ones.
                if (preg_match('/[\x{17F}\x{212A}]/u', $key) === 1) {
                    return false;
                }
                if (isset($object['seen'][$folded]) || ($object['protected'] && $key !== $folded && in_array($folded, self::KNOWN, true))) {
                    return false;
                }
                $object['seen'][$folded] = true;
                $open[] = $object;
                $protected = $object['protected'] && $key !== 'arguments';
                $sent = $object['sent'] || $key === 'params';
            } elseif ($token !== ':') {
                if ($sent && self::losesDigits($token)) {
                    return false;
                }
                $protected = array_last($open)['protected'] ?? true;
                $sent = array_last($open)['sent'] ?? false;
            }
        }

        return self::typed(json_decode($json));
    }

    /** A number that a reader with 64-bit floating point numbers takes for another one. */
    private static function losesDigits(string $token): bool
    {
        $digits = ltrim($token, '-');
        if (ctype_digit($digits)) {
            return strlen($digits) > 16 || (strlen($digits) === 16 && strcmp($digits, '9007199254740992') > 0);
        }
        if (!is_numeric($digits)) {
            return false;
        }
        $value = (float) $digits;

        return !is_finite($value) || self::decimal($digits) !== self::decimal((string) json_encode($value));
    }

    /**
     * The value of an unsigned number as its significant digits and power of ten.
     *
     * @return array{string, int}
     */
    private static function decimal(string $number): array
    {
        [$mantissa, $power] = [...explode('e', strtolower($number), 2), '0'];
        [$whole, $fraction] = [...explode('.', $mantissa, 2), ''];
        $digits = ltrim($whole . $fraction, '0');
        $significant = rtrim($digits, '0');

        return $significant === ''
            ? ['', 0]
            : [$significant, (int) $power - strlen($fraction) + strlen($digits) - strlen($significant)];
    }

    /** The members that the endpoint reads have the type that the server reads. */
    private static function typed(mixed $message): bool
    {
        $object = static fn(mixed $value): bool => $value === null || $value === [] || $value instanceof \stdClass;
        $texts = static fn(mixed $value, string ...$names): bool => !$value instanceof \stdClass || array_all(
            $names,
            static fn(string $name): bool => !isset($value->{$name}) || is_string($value->{$name}),
        );
        if (!$message instanceof \stdClass) {
            return true;
        }
        $params = $message->params ?? null;
        if (!$texts($message, 'method') || !$object($params) || !$texts($params, 'name', 'uri', 'taskId')) {
            return false;
        }
        $named = $params instanceof \stdClass ? $params : new \stdClass();
        if (!$object($named->arguments ?? null)) {
            return false;
        }
        if (($message->method ?? null) === 'completion/complete') {
            $ref = $named->ref ?? null;
            if (!$object($ref) || !$texts($ref, 'type', 'name', 'uri')) {
                return false;
            }
            $named = $ref instanceof \stdClass ? $ref : new \stdClass();
        }
        // A broken escape is replaced differently by different readers.
        $name = $named->name ?? '';
        $uri = $named->uri ?? '';

        return !str_contains((is_string($name) ? $name : '') . (is_string($uri) ? $uri : ''), "\u{FFFD}");
    }
}
