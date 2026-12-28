<?php

declare(strict_types=1);

namespace Zitadel\Auth\Jose;

use Zitadel\Auth\Failure\ZitadelTokenExpiredException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Json;

/**
 * A compact JWS with a JSON object as its payload (RFC 7515, RFC 7519).
 *
 * `parse` checks no signature. Trust the claims only after `verify` and `validate`.
 */
final readonly class ZitadelJwt
{
    private const int MAX_LENGTH = 65_536;

    /** @param array<string, mixed> $header */
    private function __construct(
        public array $header,
        public ZitadelClaims $claims,
        private string $signed,
        private string $signature,
    ) {}

    /** @throws ZitadelTokenInvalidException when the text is not a compact JWS */
    public static function parse(#[\SensitiveParameter] string $token): self
    {
        $parts = explode('.', $token);
        if (strlen($token) > self::MAX_LENGTH || count($parts) !== 3) {
            throw new ZitadelTokenInvalidException('The token is not a signed JWT.');
        }
        $header = Json::object(Base64Url::decode($parts[0]) ?? '');
        $claims = Json::object(Base64Url::decode($parts[1]) ?? '');
        $signature = Base64Url::decode($parts[2]);
        if ($header === null || $claims === null || $signature === null || array_key_exists('crit', $header)) {
            throw new ZitadelTokenInvalidException('The token cannot be read.');
        }

        return new self($header, new ZitadelClaims($claims), $parts[0] . '.' . $parts[1], $signature);
    }

    /**
     * Builds and signs a compact JWS.
     *
     * @param array<string, mixed> $claims
     * @param array<string, mixed> $header more header parameters, such as `typ`
     */
    public static function sign(ZitadelSignerInterface $signer, array $claims, array $header = []): string
    {
        $key = $signer->publicKey();
        $header = ['alg' => $key->algorithm ?? 'RS256'] + $header;
        if ($key->keyId !== null) {
            $header['kid'] = $key->keyId->value;
        }
        $signed = Base64Url::encode(Json::encode($header)) . '.' . Base64Url::encode(Json::encode($claims));

        return $signed . '.' . Base64Url::encode($signer->sign($signed));
    }

    public function keyId(): ?ZitadelKeyId
    {
        $keyId = $this->header['kid'] ?? null;

        return is_string($keyId) && $keyId !== '' ? new ZitadelKeyId($keyId) : null;
    }

    public function algorithm(): string
    {
        $algorithm = $this->header['alg'] ?? null;

        return is_string($algorithm) ? $algorithm : '';
    }

    /**
     * @param list<ZitadelAlgorithmInterface> $algorithms the only algorithms that are accepted
     * @throws ZitadelTokenInvalidException when the algorithm is not accepted or the signature is wrong
     */
    public function verify(ZitadelPublicKey $key, array $algorithms): void
    {
        $this->verifyAny([$key], $algorithms);
    }

    /**
     * Passes when one of the keys verifies the signature.
     *
     * @param list<ZitadelPublicKey> $keys
     * @param list<ZitadelAlgorithmInterface> $algorithms the only algorithms that are accepted
     * @throws ZitadelTokenInvalidException when the algorithm is not accepted or the signature is wrong
     */
    public function verifyAny(array $keys, array $algorithms): void
    {
        foreach ($algorithms as $algorithm) {
            if ($algorithm->name() === $this->algorithm()) {
                if (array_any($keys, fn(ZitadelPublicKey $key): bool => $algorithm->verify($key, $this->signed, $this->signature))) {
                    return;
                }
                break;
            }
        }
        throw new ZitadelTokenInvalidException('The signature of the token is not accepted.');
    }

    /**
     * Checks `iss`, `aud`, `exp`, `nbf`, `iat` and, when it is given, `typ`.
     *
     * @param non-empty-list<ZitadelAudience> $audiences one of them must be in `aud`
     * @param int $leeway seconds of clock difference that are allowed
     * @throws ZitadelTokenExpiredException when the token is past its expiry
     * @throws ZitadelTokenInvalidException when another check fails
     */
    public function validate(
        ZitadelIssuer $issuer,
        array $audiences,
        int $now,
        ?string $type = null,
        int $leeway = 60,
    ): void {
        if ($type !== null) {
            $typ = $this->header['typ'] ?? null;
            $typ = is_string($typ) ? preg_replace('#^application/#i', '', $typ) : null;
            if (strcasecmp((string) $typ, $type) !== 0) {
                throw new ZitadelTokenInvalidException('The token has the wrong type.');
            }
        }
        if ($this->claims->string('iss') !== $issuer->value) {
            throw new ZitadelTokenInvalidException('The token is from another issuer.');
        }
        $wanted = array_map(static fn(ZitadelAudience $audience): string => $audience->value, $audiences);
        if (array_intersect($wanted, $this->claims->strings('aud')) === []) {
            throw new ZitadelTokenInvalidException('The token is for another audience.');
        }
        $expiry = $this->claims->time('exp');
        if ($expiry === null) {
            throw new ZitadelTokenInvalidException('The token has no expiry.');
        }
        if ($expiry + $leeway <= $now) {
            throw new ZitadelTokenExpiredException('The token expired.');
        }
        foreach (['nbf', 'iat'] as $name) {
            $time = $this->claims->time($name);
            if ($time === null && array_key_exists($name, $this->claims->all())) {
                throw new ZitadelTokenInvalidException('The token has a time that is not a number.');
            }
            if ($time > $now + $leeway) {
                throw new ZitadelTokenInvalidException('The token is not valid yet.');
            }
        }
    }
}
