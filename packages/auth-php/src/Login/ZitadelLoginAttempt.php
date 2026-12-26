<?php

declare(strict_types=1);

namespace Zitadel\Auth\Login;

use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Internal\Json;

/**
 * The record of one login, valid for 10 minutes and for one use.
 */
final readonly class ZitadelLoginAttempt
{
    public const int LIFE_SECONDS = 600;

    /**
     * @param list<string> $scopes the asked scopes; a server does not repeat them when it grants all
     * @param list<string> $resources the APIs that the login asked for
     * @param array<string, string> $projects the ZITADEL v4 project of a resource
     */
    public function __construct(
        public string $state,
        public string $nonce,
        #[\SensitiveParameter]
        public string $verifier,
        public string $returnTo,
        public int $createdAt,
        public ?ZitadelAssurance $assurance = null,
        public array $scopes = [],
        public ?string $team = null,
        public array $resources = [],
        public array $projects = [],
    ) {}

    /** @return array<string, mixed> */
    public function toArray(): array
    {
        $assurance = $this->assurance === null ? null : array_filter([
            'mfa' => $this->assurance->mfa,
            'maxAgeSeconds' => $this->assurance->maxAgeSeconds,
            'acrValues' => $this->assurance->acr,
        ], static fn(mixed $v): bool => $v !== null && $v !== false && $v !== []);

        return array_filter([
            'state' => $this->state,
            'nonce' => $this->nonce,
            'verifier' => $this->verifier,
            'return_to' => $this->returnTo,
            'scopes' => $this->scopes === [] ? null : $this->scopes,
            'created_at' => $this->createdAt,
            'team' => $this->team,
            'assurance' => $assurance === [] ? null : $assurance,
            'resources' => $this->resources === [] ? null : $this->resources,
            'projects' => $this->projects === [] ? null : $this->projects,
        ], static fn(mixed $v): bool => $v !== null);
    }

    /** @param array<array-key, mixed> $data */
    public static function fromArray(array $data): ?self
    {
        $state = $data['state'] ?? null;
        $nonce = $data['nonce'] ?? null;
        $verifier = $data['verifier'] ?? null;
        $returnTo = $data['return_to'] ?? null;
        $createdAt = $data['created_at'] ?? null;
        if (!is_string($state) || !is_string($nonce) || !is_string($verifier) || !is_string($returnTo) || !is_int($createdAt)) {
            return null;
        }
        $assurance = null;
        $rule = $data['assurance'] ?? null;
        if (is_array($rule)) {
            $age = $rule['maxAgeSeconds'] ?? null;
            $acr = Json::strings($rule['acrValues'] ?? null);
            $assurance = new ZitadelAssurance(($rule['mfa'] ?? false) === true, is_int($age) && $age > 0 ? new \DateInterval('PT' . $age . 'S') : null, $acr);
        }

        $team = $data['team'] ?? null;
        $projects = [];
        foreach (Json::map($data['projects'] ?? null) ?? [] as $resource => $project) {
            if (is_string($project)) {
                $projects[$resource] = $project;
            }
        }

        return new self(
            $state,
            $nonce,
            $verifier,
            $returnTo,
            $createdAt,
            $assurance,
            Json::strings($data['scopes'] ?? null),
            is_string($team) ? $team : null,
            Json::strings($data['resources'] ?? null),
            $projects,
        );
    }

    /** @return array<string, mixed> */
    public function __debugInfo(): array
    {
        return ['returnTo' => $this->returnTo, 'createdAt' => $this->createdAt];
    }
}
