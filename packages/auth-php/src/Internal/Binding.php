<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelChallenge;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;

/**
 * Decides how a token was sent and whether that fits the key that it is bound to. The resource
 * guard, the guard of an API and the MCP endpoint share it.
 *
 * @internal
 */
final class Binding
{
    public const string BEARER = 'Bearer';

    public const string DPOP = 'DPoP';

    /**
     * The access token and its scheme. Without a scheme there is no token. A token in the query,
     * two headers, or a value that is no token is invalid.
     *
     * @return array{scheme: self::BEARER|self::DPOP|null, token: string, invalid: bool}
     */
    public static function token(ServerRequestInterface $request): array
    {
        $values = $request->getHeader('Authorization');
        if (array_key_exists('access_token', $request->getQueryParams()) || count($values) > 1) {
            return ['scheme' => self::BEARER, 'token' => '', 'invalid' => true];
        }
        [$name, $value] = explode(' ', $values[0] ?? '', 2) + [1 => ''];
        $scheme = match (strtolower($name)) {
            'bearer' => self::BEARER,
            'dpop' => self::DPOP,
            default => null,
        };
        if ($scheme === null) {
            return ['scheme' => null, 'token' => '', 'invalid' => false];
        }
        $value = trim($value);
        $invalid = $value === '' || preg_match('/[\s,]/', $value) === 1;

        return ['scheme' => $scheme, 'token' => $invalid ? '' : $value, 'invalid' => $invalid];
    }

    /**
     * Whether a request names a token scheme, `Bearer` or `DPoP`, in any Authorization header. Only
     * the scheme counts, so a malformed or empty token counts too. Such a request is decided by its
     * token alone, and the session cookie is never read for it.
     */
    public static function carriesToken(ServerRequestInterface $request): bool
    {
        return array_any($request->getHeader('Authorization'), static function (string $value): bool {
            [$name] = preg_split('/\s+/', trim($value), 2) ?: [''];

            return in_array(strtolower($name), ['bearer', 'dpop'], true);
        });
    }

    /**
     * The first DPoP checker.
     *
     * @param array<ZitadelProofCheckerInterface> $checkers
     */
    public static function schemeChecker(array $checkers): ?SchemeChecker
    {
        return array_find($checkers, static fn(ZitadelProofCheckerInterface $c): bool => $c instanceof SchemeChecker && $c->bindsKey());
    }

    /**
     * Whether a token can come with `Bearer` at all.
     *
     * @param array<ZitadelProofCheckerInterface> $checkers
     */
    public static function allowsBearer(array $checkers): bool
    {
        return !array_any($checkers, static fn(ZitadelProofCheckerInterface $c): bool => $c instanceof SchemeChecker && !$c->allowsBearer());
    }

    /**
     * The request as sent to the public address of the API, so that no checker reads it from the
     * Host header. The header is set to the public host too, without a default port, which is
     * what a client signs.
     */
    public static function public(ServerRequestInterface $request, ZitadelResourceUrl $address): ServerRequestInterface
    {
        $public = new \Uri\Rfc3986\Uri($address->value);

        return $request->withUri(
            $request->getUri()
                ->withScheme((string) $public->getScheme())
                ->withHost((string) $public->getHost())
                ->withPort($public->getPort()),
        );
    }

    /**
     * Checks the proofs of a verified token that came with the scheme. The headers are added to
     * the answer, also after a refusal.
     *
     * @param array<ZitadelProofCheckerInterface> $checkers
     * @return array{array<string, string>, ?BindingRefusal}
     */
    public static function check(ServerRequestInterface $request, string $scheme, ZitadelClaims $claims, array $checkers): array
    {
        $scheming = self::schemeChecker($checkers) !== null;
        $confirmation = $claims->get('cnf');
        $key = is_array($confirmation) ? ($confirmation['jkt'] ?? null) : null;
        $refused = match (true) {
            $scheme === self::DPOP => !$scheming || !is_string($key) || $key === '',
            // A token that is bound to a key is worthless without a check of that key.
            $confirmation !== null && ($scheming || !array_any($checkers, static fn(ZitadelProofCheckerInterface $c): bool => $c->bindsKey())) => true,
            default => $scheming && !self::allowsBearer($checkers),
        };
        if ($refused) {
            return [[], new BindingRefusal(401, 'invalid_token', ZitadelErrorCode::ProofInvalid)];
        }
        $headers = [];
        foreach ($checkers as $checker) {
            if ($checker instanceof SchemeChecker && $scheme !== self::DPOP) {
                continue;
            }
            try {
                $headers = [...$headers, ...$checker->check($request, $claims)];
            } catch (ZitadelTemporaryException $e) {
                return [$headers, new BindingRefusal($e->errorCode->httpStatus(), 'invalid_token', $e->errorCode, $e)];
            } catch (ZitadelAuthException $e) {
                $added = $e->getPrevious();
                $headers = [...$headers, ...($added instanceof ProofHeaders ? $added->headers : [])];
                $name = $scheme === self::DPOP && $e->serverError !== null && $e->serverError !== '' ? $e->serverError : 'invalid_token';

                return [$headers, new BindingRefusal(401, $name, $e->errorCode, $e)];
            }
        }

        return [$headers, null];
    }

    /**
     * The challenges of an API with these checkers. The one of the scheme that was used comes
     * first and carries the error. An API that needs DPoP has no `Bearer` challenge.
     *
     * @param array<string, string> $parameters
     * @param array<ZitadelProofCheckerInterface> $checkers
     * @return non-empty-list<ZitadelChallenge>
     */
    public static function challenges(array $parameters, ?string $scheme, array $checkers): array
    {
        $checker = self::schemeChecker($checkers);
        if ($checker === null) {
            return [new ZitadelChallenge(self::BEARER, $parameters)];
        }
        $algorithms = ['algs' => implode(' ', $checker->algorithms())];
        if (!self::allowsBearer($checkers)) {
            return [new ZitadelChallenge(self::DPOP, $parameters + $algorithms)];
        }
        $quiet = array_diff_key($parameters, ['error' => true, 'error_description' => true]);

        return $scheme === self::DPOP
            ? [new ZitadelChallenge(self::DPOP, $parameters + $algorithms), new ZitadelChallenge(self::BEARER, $quiet)]
            : [new ZitadelChallenge(self::BEARER, $parameters), new ZitadelChallenge(self::DPOP, $quiet + $algorithms)];
    }
}
