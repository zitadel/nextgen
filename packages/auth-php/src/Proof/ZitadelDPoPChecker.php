<?php

declare(strict_types=1);

namespace Zitadel\Auth\Proof;

use Psr\Clock\ClockInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelProofInvalidException;
use Zitadel\Auth\Failure\ZitadelProofRepeatedException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Internal\Dpop;
use Zitadel\Auth\Internal\ProofHeaders;
use Zitadel\Auth\Internal\SchemeChecker;
use Zitadel\Auth\Jose\ZitadelAlgorithmInterface;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Jose\ZitadelPublicKey;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;
use Zitadel\Auth\Jose\ZitadelThumbprint;
use Zitadel\Auth\Port\ZitadelQuota;

/**
 * Checks DPoP proofs (RFC 9449 4.3). Give it to a protected resource, to the reject guard or to
 * the MCP endpoint. The request must have the public address of the API as its URI.
 */
final readonly class ZitadelDPoPChecker implements SchemeChecker
{
    /** The most that the MCP DPoP profile allows. */
    private const int MAX_WINDOW = 300;

    /** A proof with an RSA key of 4096 bits fits. */
    private const int MAX_PROOF = 4096;

    private const array PRIVATE_MEMBERS = ['d', 'p', 'q', 'dp', 'dq', 'qi', 'oth', 'k'];

    /** @var non-empty-list<ZitadelAlgorithmInterface> */
    private array $accepted;

    private int $window;

    /**
     * @param ZitadelReplayGuard $replayGuard refuses a proof that was used before; several servers
     *                                        must share its cache
     * @param list<string> $algorithms the accepted algorithms of proofs
     * @param \DateInterval|null $window how far `iat` can be from now; five minutes, the most, when unset
     * @param ZitadelSealer|null $nonce needs a nonce of this server in each proof; the sealer makes
     *                                  it, so servers need no shared state for it
     * @param bool $allowBearer also accepts tokens that are bound to no key, sent with `Bearer`;
     *                          a bound token is never accepted with `Bearer`
     * @param int $maxProofsPerUser the most unexpired proofs that one user and client can hold, by
     *                              the `iss`, `sub` and `client_id` of the token; a token without `sub`
     *                              counts against its key
     */
    public function __construct(
        private ZitadelReplayGuard $replayGuard,
        private ClockInterface $clock,
        private array $algorithms = ['RS256', 'PS256', 'ES256', 'ES384', 'EdDSA'],
        ?\DateInterval $window = null,
        private ?ZitadelSealer $nonce = null,
        private bool $allowBearer = false,
        public int $maxProofsPerUser = 5000,
    ) {
        if ($maxProofsPerUser < 1) {
            throw new ZitadelConfigInvalidException('maxProofsPerUser', 'must be at least 1');
        }
        $this->window = $window === null
            ? self::MAX_WINDOW
            : new \DateTimeImmutable('@0')->add($window)->getTimestamp();
        if ($this->window <= 0 || $this->window > self::MAX_WINDOW) {
            throw new ZitadelConfigInvalidException('window', 'must be positive and at most five minutes');
        }
        $accepted = [];
        foreach ($algorithms as $name) {
            $accepted[] = ZitadelStandardAlgorithms::named($name)
                ?? throw new ZitadelConfigInvalidException('algorithms', 'holds a name that is not accepted');
        }
        $this->accepted = $accepted !== [] ? $accepted : throw new ZitadelConfigInvalidException('algorithms', 'must not be empty');
    }

    #[\Override]
    public function bindsKey(): bool
    {
        return true;
    }

    /** @internal */
    #[\Override]
    public function algorithms(): array
    {
        return $this->algorithms !== [] ? $this->algorithms : throw new ZitadelConfigInvalidException('algorithms', 'must not be empty');
    }

    /** @internal */
    #[\Override]
    public function allowsBearer(): bool
    {
        return $this->allowBearer;
    }

    #[\Override]
    public function check(ServerRequestInterface $request, ZitadelClaims $claims): array
    {
        $proofs = $request->getHeader(Dpop::HEADER);
        $authorization = $request->getHeader('Authorization');
        if (count($proofs) !== 1 || strlen($proofs[0]) > self::MAX_PROOF || count($authorization) !== 1) {
            throw self::refused('invalid_dpop_proof');
        }
        [$scheme, $token] = explode(' ', $authorization[0], 2) + [1 => ''];
        $token = trim($token);
        if (strcasecmp($scheme, 'DPoP') !== 0 || $token === '') {
            throw self::refused('invalid_token');
        }

        // The key that the proof carries, and the signature made with it.
        [$proof, $key] = $this->signed($proofs[0]);

        // The request that it was made for.
        $method = $proof->claims->get('htm');
        $address = $proof->claims->get('htu');
        $uri = $request->getUri();
        $expected = $uri->getHost() === '' ? null : Dpop::target((string) $uri);
        if ($method !== $request->getMethod() || !is_string($address) || $expected === null || Dpop::target($address) !== $expected) {
            throw self::refused('invalid_dpop_proof');
        }

        // Its time and its ID.
        $now = $this->clock->now();
        $seconds = (float) $now->format('U.u');
        $issued = $proof->claims->get('iat');
        $id = $proof->claims->string('jti');
        if (
            (!is_int($issued) && !is_float($issued)) || abs($seconds - $issued) > $this->window
            || $id === null || $proof->claims->get('ath') !== Dpop::hash($token)
        ) {
            throw self::refused('invalid_dpop_proof');
        }

        // The binding of the token.
        $thumbprint = ZitadelThumbprint::of($key);
        $confirmation = $claims->get('cnf');
        $wanted = is_array($confirmation) ? ($confirmation['jkt'] ?? null) : null;
        if (!is_string($wanted) || !hash_equals($thumbprint, $wanted)) {
            throw self::refused('invalid_token');
        }

        $headers = $this->checkNonce($proof->claims->string('nonce'), $now->getTimestamp());

        // Last, so that only a proof that holds is used up. The entry must outlive the last
        // moment at which the proof is fresh.
        $life = (int) ceil($issued - $seconds) + $this->window + 1;
        $quota = new ZitadelQuota(self::owner($claims, $thumbprint), $this->maxProofsPerUser);
        if (!$this->replayGuard->first('dpop', $thumbprint . '.' . $id, $life, $quota)) {
            throw new ZitadelProofRepeatedException('The proof was used before.', standard: Dpop::STANDARD, serverError: 'invalid_dpop_proof');
        }

        return $headers;
    }

    /**
     * The owner of a proof: one user and client. A token without `sub` counts against its key, so
     * that such tokens do not share one limit. All libraries write the same text.
     */
    private static function owner(ZitadelClaims $claims, string $thumbprint): string
    {
        $subject = $claims->string('sub');
        $client = $claims->get('client_id');
        $issuer = $claims->get('iss');

        return json_encode(
            [
                $subject === null ? 'jkt' : 'sub',
                is_string($issuer) ? $issuer : null,
                $subject ?? $thumbprint,
                is_string($client) ? $client : null,
            ],
            JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_LINE_TERMINATORS,
        );
    }

    /** @return array{ZitadelJwt, ZitadelPublicKey} the proof and the key that signed it */
    private function signed(#[\SensitiveParameter] string $text): array
    {
        try {
            $proof = ZitadelJwt::parse($text);
            $jwk = $proof->header['jwk'] ?? null;
            if (
                ($proof->header['typ'] ?? null) !== Dpop::TYPE || !is_array($jwk)
                || array_intersect_key($jwk, array_flip(self::PRIVATE_MEMBERS)) !== []
            ) {
                throw self::refused('invalid_dpop_proof');
            }
            // Only the key material counts, not what the client says about it.
            unset($jwk['alg'], $jwk['kid']);
            $public = [];
            foreach ($jwk as $name => $value) {
                $public[(string) $name] = $value;
            }
            $key = ZitadelPublicKey::fromJwk($public);
            $proof->verify($key, $this->accepted);

            return [$proof, $key];
        } catch (ZitadelTokenInvalidException) {
            throw self::refused('invalid_dpop_proof');
        }
    }

    /** @return array<string, string> a new nonce, when the client needs one */
    private function checkNonce(?string $value, int $now): array
    {
        if ($this->nonce === null) {
            return [];
        }
        $age = null;
        try {
            $plain = $value === null ? '' : $this->nonce->open(Dpop::NONCE_PURPOSE, $value);
            if (preg_match('/^[0-9]{1,18}$/D', $plain) === 1) {
                $age = $now - (int) $plain;
            }
        } catch (ZitadelTokenInvalidException) {
            // A value of another server is as good as none.
        }
        $valid = $age !== null && abs($age) <= $this->window;
        if ($valid && $age <= $this->window / 2) {
            return [];
        }
        $headers = [Dpop::NONCE_HEADER => $this->nonce->seal(Dpop::NONCE_PURPOSE, (string) $now)];

        return $valid ? $headers : throw self::refused('use_dpop_nonce', new ProofHeaders($headers));
    }

    /** A refusal with the error name that the challenge tells. */
    private static function refused(string $error, ?ProofHeaders $headers = null): ZitadelProofInvalidException
    {
        return new ZitadelProofInvalidException('The proof of the request is not accepted.', $headers, Dpop::STANDARD, $error);
    }
}
