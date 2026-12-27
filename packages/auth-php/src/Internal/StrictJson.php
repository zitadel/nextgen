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
        if (preg_match_all('/"(?:[^"\\\\]++|\\\\.)*+"|[{}\[\]:]/s', $json, $matches) === false) {
            return false;
        }
        $tokens = $matches[0];
        /** @var list<array{seen: array<string, true>, protected: bool}> $open */
        $open = [];
        $protected = true;
        foreach ($tokens as $index => $token) {
            if ($token === '{' || $token === '[') {
                $open[] = ['seen' => [], 'protected' => $protected];
            } elseif ($token === '}' || $token === ']') {
                array_pop($open);
                $protected = array_last($open)['protected'] ?? true;
            } elseif (($tokens[$index + 1] ?? null) === ':') {
                $object = array_pop($open);
                $key = json_decode($token);
                if ($object === null || !is_string($key)) {
                    return false;
                }
                $folded = strtolower($key);
                if (isset($object['seen'][$folded]) || ($object['protected'] && $key !== $folded && in_array($folded, self::KNOWN, true))) {
                    return false;
                }
                $object['seen'][$folded] = true;
                $open[] = $object;
                $protected = $object['protected'] && $key !== 'arguments';
            } elseif ($token !== ':') {
                $protected = array_last($open)['protected'] ?? true;
            }
        }

        return true;
    }
}
