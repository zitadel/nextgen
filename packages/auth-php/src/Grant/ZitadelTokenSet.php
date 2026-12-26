<?php

declare(strict_types=1);

namespace Zitadel\Auth\Grant;

use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelIdToken;
use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Identifier\ZitadelScope;

/**
 * The tokens of one answer of the token endpoint.
 */
final readonly class ZitadelTokenSet
{
    /**
     * @param int|null $expiresAt when the access token expires, in seconds
     * @param list<ZitadelScope> $scopes
     */
    public function __construct(
        public ZitadelAccessToken $accessToken,
        public ?int $expiresAt = null,
        public ?ZitadelRefreshToken $refreshToken = null,
        public ?ZitadelIdToken $idToken = null,
        public array $scopes = [],
    ) {}

    /**
     * The stored form, with the same names in all Zitadel auth libraries.
     *
     * @return array<string, mixed>
     */
    public function toArray(): array
    {
        return array_filter([
            'access_token' => $this->accessToken->reveal(),
            'expires_at' => $this->expiresAt,
            'refresh_token' => $this->refreshToken?->reveal(),
            'id_token' => $this->idToken?->reveal(),
            'scopes' => array_map(static fn(ZitadelScope $s): string => $s->value, $this->scopes),
        ], static fn(mixed $value): bool => $value !== null && $value !== []);
    }

    /** @param array<array-key, mixed> $data */
    public static function fromArray(#[\SensitiveParameter] array $data): ?self
    {
        $text = static function (string $name) use ($data): ?string {
            $value = $data[$name] ?? null;

            return is_string($value) && $value !== '' ? $value : null;
        };
        $access = $text('access_token');
        if ($access === null) {
            return null;
        }
        $refresh = $text('refresh_token');
        $id = $text('id_token');
        $expires = $data['expires_at'] ?? null;
        $scopes = [];
        foreach (is_array($data['scopes'] ?? null) ? $data['scopes'] : [] as $scope) {
            if (is_string($scope)) {
                $scopes[] = new ZitadelScope($scope);
            }
        }

        return new self(
            new ZitadelAccessToken($access),
            is_int($expires) ? $expires : null,
            $refresh === null ? null : new ZitadelRefreshToken($refresh),
            $id === null ? null : new ZitadelIdToken($id),
            $scopes,
        );
    }
}
