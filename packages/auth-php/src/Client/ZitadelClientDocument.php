<?php

declare(strict_types=1);

namespace Zitadel\Auth\Client;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Credential\ZitadelPublicCredential;
use Zitadel\Auth\Credential\ZitadelSignedCredential;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Internal\Address;
use Zitadel\Auth\Internal\SystemClock;
use Zitadel\Auth\Jose\ZitadelSignerInterface;
use Zitadel\Auth\Metadata\ZitadelServerMetadata;

/**
 * A Client ID Metadata Document: the address of this document is the client ID. The client is
 * public and protected by PKCE, or it proves itself with the key of the signer.
 */
final readonly class ZitadelClientDocument implements ZitadelRegistrationInterface, \JsonSerializable
{
    public int $cacheSeconds;

    public function __construct(
        public string $url,
        public ZitadelClientInfo $info,
        ?\DateInterval $cacheFor = null,
        private ?ZitadelSignerInterface $signer = null,
        private ClockInterface $clock = new SystemClock(),
    ) {
        $uri = \Uri\Rfc3986\Uri::parse($url);
        if (
            $uri === null || $uri->getScheme() !== 'https' || in_array($uri->getRawPath(), ['', '/'], true)
            || $uri->getRawFragment() !== null || $uri->getRawUserInfo() !== null
            || preg_match('#/\.\.?(/|$)#', $uri->getRawPath()) === 1
        ) {
            throw new ZitadelConfigInvalidException('clientDocument', 'must be an https address with a path');
        }
        $start = new \DateTimeImmutable('@0');
        $seconds = $cacheFor === null ? 3600 : $start->add($cacheFor)->getTimestamp();
        if ($seconds < 0) {
            throw new ZitadelConfigInvalidException('clientDocument', 'must not have a negative cache time');
        }
        $this->cacheSeconds = $seconds;
    }

    #[\Override]
    public function client(ZitadelServerMetadata $server): ?ZitadelRegisteredClient
    {
        if (($server->values['client_id_metadata_document_supported'] ?? false) !== true) {
            return null;
        }
        $id = new ZitadelClientId($this->url);

        return new ZitadelRegisteredClient($id, $this->signer === null
            ? new ZitadelPublicCredential($id)
            : new ZitadelSignedCredential($this->signer, $id, $server->issuer, $this->clock));
    }

    /** A redirect address of a native app: not web, or on a loopback host. */
    private static function isLocal(string $url): bool
    {
        $uri = \Uri\Rfc3986\Uri::parse($url);

        return $uri === null || !in_array($uri->getScheme(), ['http', 'https'], true)
            || Address::isLoopback((string) $uri->getHost());
    }

    /** @return array<string, mixed> */
    #[\Override]
    public function jsonSerialize(): array
    {
        return array_filter([
            'client_id' => $this->url,
            'client_name' => $this->info->name,
            'client_uri' => $this->info->clientUrl,
            'application_type' => $this->info->applicationType ?? (array_all($this->info->redirectUrls, self::isLocal(...)) ? 'native' : 'web'),
            'redirect_uris' => $this->info->redirectUrls,
            'grant_types' => ['authorization_code', 'refresh_token'],
            'response_types' => ['code'],
            'token_endpoint_auth_method' => $this->signer === null ? 'none' : 'private_key_jwt',
            'jwks' => $this->signer === null ? null : ['keys' => [$this->signer->publicKey()->toJwk()]],
        ], static fn(mixed $v): bool => $v !== null);
    }
}
