<?php

declare(strict_types=1);

namespace Zitadel\Auth\Authorize;

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Internal\Json;

/**
 * How strong and how new a login must be (RFC 9470).
 */
final readonly class ZitadelAssurance implements \JsonSerializable
{
    public ?int $maxAgeSeconds;

    /**
     * @param bool $mfa the login must use more than one factor
     * @param \DateInterval|null $maxAge the login must not be older; greater than 0
     * @param list<string> $acr one of these `acr` values is needed, when the list is not empty
     */
    public function __construct(
        public bool $mfa = false,
        ?\DateInterval $maxAge = null,
        public array $acr = [],
    ) {
        $seconds = $maxAge === null ? null : new \DateTimeImmutable('@0')->add($maxAge)->getTimestamp();
        if ($seconds !== null && $seconds < 1) {
            throw new ZitadelConfigInvalidException('assurance.maxAge', 'must be positive');
        }
        $this->maxAgeSeconds = $seconds;
    }

    /**
     * @param list<string> $amr the methods of the login (RFC 8176)
     * @param list<string> $mfaAcrValues the `acr` values that count as multi-factor
     */
    public function isMet(
        ?string $acr,
        array $amr,
        ?int $authTime,
        int $now,
        array $mfaAcrValues = ['mfa'],
        int $leeway = 60,
    ): bool {
        if ($this->mfa && !in_array('mfa', $amr, true) && !in_array($acr, $mfaAcrValues, true)) {
            return false;
        }
        if ($this->acr !== [] && !in_array($acr, $this->acr, true)) {
            return false;
        }

        return $this->maxAgeSeconds === null
            || ($authTime !== null && $authTime + $this->maxAgeSeconds + $leeway >= $now);
    }

    /** Reads the form that every Zitadel auth library writes. */
    public static function fromArray(mixed $data): ?self
    {
        if (!is_array($data)) {
            return null;
        }
        $age = $data['maxAgeSeconds'] ?? null;

        return new self(
            ($data['mfa'] ?? false) === true,
            is_int($age) && $age > 0 ? new \DateInterval('PT' . $age . 'S') : null,
            Json::strings($data['acrValues'] ?? null),
        );
    }

    /** The form that every Zitadel auth library writes, with whole seconds. */
    #[\Override]
    public function jsonSerialize(): \stdClass
    {
        return (object) array_filter([
            'mfa' => $this->mfa,
            'maxAgeSeconds' => $this->maxAgeSeconds,
            'acrValues' => $this->acr,
        ], static fn(mixed $v): bool => $v !== null && $v !== false && $v !== []);
    }
}
