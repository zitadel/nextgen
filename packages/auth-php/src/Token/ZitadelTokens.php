<?php

declare(strict_types=1);

namespace Zitadel\Auth\Token;

use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelCredentialInterface;
use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Dialect\ZitadelV5Dialect;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Grant\ZitadelAssertionGrant;
use Zitadel\Auth\Grant\ZitadelRefreshGrant;
use Zitadel\Auth\Grant\ZitadelRevocation;
use Zitadel\Auth\Grant\ZitadelServiceGrant;
use Zitadel\Auth\Grant\ZitadelTokenClient;
use Zitadel\Auth\Grant\ZitadelTokenRenewer;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\ProofSource;
use Zitadel\Auth\Internal\Revocations;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Jose\ZitadelSignerInterface;
use Zitadel\Auth\Jose\ZitadelThumbprint;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Middleware\ZitadelRouteHandler;
use Zitadel\Auth\Port\ZitadelServices;
use Zitadel\Auth\Proof\ZitadelProofSenderInterface;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * The operations that change the tokens of a session. The caller saves the returned session.
 */
final readonly class ZitadelTokens
{
    /**
     * @param list<ZitadelSecret> $secrets seal the cached service tokens
     */
    public function __construct(
        private ZitadelTokenRenewer $renewer,
        private ZitadelTokenClient $client,
        private ZitadelDiscovery $discovery,
        private ZitadelServices $services,
        private array $secrets = [],
        private ?ZitadelProofSenderInterface $proof = null,
        private ZitadelDialectInterface $dialect = new ZitadelV5Dialect(),
        private ?ZitadelClientId $clientId = null,
    ) {}

    /**
     * The session with a current token for one API (RFC 8707). Save it, because the refresh token
     * changes.
     *
     * @throws ZitadelConfigInvalidException when the login did not ask for this API
     * @throws ZitadelLoginRequiredException when the session has no refresh token, or when a server
     *     other than ZITADEL v4 has no grant for this API
     * @throws ZitadelTokenInvalidException when a new JWT names neither the API nor its project
     */
    public function accessTokenFor(ZitadelUserSession $session, ZitadelResourceUrl $resource): ZitadelUserSession
    {
        if (!array_key_exists($resource->value, $session->resources)) {
            throw new ZitadelConfigInvalidException('resource', 'is not one that the login asked for');
        }
        $held = $session->resources[$resource->value];
        if ($held !== null && ($held->expiresAt === null || $held->expiresAt - 30 > $this->services->clock->now()->getTimestamp())) {
            return $session;
        }
        $refresh = $session->tokens->refreshToken ?? throw new ZitadelLoginRequiredException();
        try {
            $set = $this->renewer->renew(new ZitadelRefreshGrant($refresh, $held->scopes ?? [], $resource));
        } catch (ZitadelServerRefusedException $e) {
            // nextgen grants only the first API of a login, so another one needs its own login.
            if ($e->serverError !== 'invalid_target' || $this->dialect instanceof ZitadelV4Dialect) {
                throw $e;
            }
            throw new ZitadelLoginRequiredException(
                new \Uri\Rfc3986\Uri(ZitadelRouteHandler::LOGIN . '?resource=' . rawurlencode($resource->value)),
                $e,
            );
        }
        // A used refresh token is gone, so the login keeps the new one, also when the token is refused.
        $tokens = $session->tokens;
        // ZITADEL v4 also cancels the old access token of the login, also when the new one is
        // refused for the API.
        $v4 = $this->dialect instanceof ZitadelV4Dialect;
        $session = $session->withTokens(new ZitadelTokenSet(
            $v4 ? $set->accessToken : $tokens->accessToken,
            $v4 ? $set->expiresAt : $tokens->expiresAt,
            $set->refreshToken ?? $refresh,
            $tokens->idToken,
            $tokens->scopes,
        ));
        // ZITADEL v4 ignores `resource` and names the project instead.
        $project = $v4 ? ($session->resourceProjects[$resource->value] ?? null) : null;
        if (!self::names($set->accessToken, $project->value ?? $resource->value)) {
            throw new ZitadelTokenInvalidException('The new token is for another API.', session: $session);
        }

        return $session->withResourceTokens($resource, new ZitadelTokenSet(
            $set->accessToken,
            $set->expiresAt,
            scopes: $set->scopes === [] ? ($held->scopes ?? []) : $set->scopes,
        ));
    }

    /** An opaque token has no claims that the library can read, so only a JWT can be refused. */
    private static function names(#[\SensitiveParameter] ZitadelAccessToken $token, string $audience): bool
    {
        try {
            $claims = ZitadelJwt::parse($token->reveal())->claims;
        } catch (ZitadelTokenInvalidException) {
            return true;
        }

        return in_array($audience, $claims->strings('aud'), true);
    }

    /** The token of the login, as a token source. */
    public function session(ZitadelUserSession $session): ZitadelTokenSourceInterface
    {
        return new readonly class ($session, $this->proof) implements ZitadelTokenSourceInterface, ProofSource {
            public function __construct(
                private ZitadelUserSession $session,
                private ?ZitadelProofSenderInterface $proof,
            ) {}

            #[\Override]
            public function proofSender(): ?ZitadelProofSenderInterface
            {
                return $this->proof;
            }

            #[\Override]
            public function token(): ZitadelAccessToken
            {
                return $this->session->accessToken();
            }
        };
    }

    /**
     * Revokes a refresh or an access token at the server (RFC 7009). No service token source gives it
     * again, and it is removed from the cache.
     */
    public function revoke(#[\SensitiveParameter] ZitadelRefreshToken|ZitadelAccessToken $token): void
    {
        try {
            new ZitadelRevocation($this->client)->revoke($token);
        } finally {
            Revocations::of($this->services->clock)->revoke($token->reveal());
        }
    }

    /**
     * Tokens without a user (client credentials), for the application or, with `credential`, for
     * another client. The tokens of a credential stay in the source and are not shared.
     *
     * @param list<ZitadelScope> $scopes
     * @param list<ZitadelProjectId> $projects ZITADEL v4 projects that the token is for
     */
    public function service(
        ?ZitadelCredentialInterface $credential = null,
        array $scopes = [],
        ?ZitadelResourceUrl $resource = null,
        array $projects = [],
    ): ZitadelServiceTokenSource {
        $scopes = $this->wanted($scopes, $projects);
        $grant = new ZitadelServiceGrant($scopes, $resource);
        if ($credential !== null || $this->clientId === null) {
            $client = $credential === null ? $this->client : $this->client->withCredential($credential);

            return new ZitadelServiceTokenSource($client, $grant, $this->services->clock, proof: $this->proof);
        }

        return ZitadelServiceTokenSource::cached($this->client, $grant, $this->services, $this->secrets, $this->clientId->value, $scopes, $resource, $this->proof);
    }

    /**
     * Tokens for a service account that signs assertions (RFC 7523).
     *
     * @param list<ZitadelScope> $scopes
     * @param ZitadelResourceUrl|null $resource tells the cached tokens of APIs apart
     * @param list<ZitadelProjectId> $projects ZITADEL v4 projects that the token is for
     */
    public function assertion(
        string $subject,
        ZitadelSignerInterface $signer,
        array $scopes = [],
        ?ZitadelResourceUrl $resource = null,
        array $projects = [],
    ): ZitadelServiceTokenSource {
        $scopes = $this->wanted($scopes, $projects);
        $issuer = $this->discovery->metadata()->issuer;
        $grant = new ZitadelAssertionGrant($signer, new ZitadelUserId($subject), $issuer, $this->services->clock, $scopes);
        $key = $signer->publicKey();
        $owner = implode("\n", [
            'assertion:' . $subject,
            $key->keyId->value ?? '',
            ZitadelThumbprint::of($key),
            $issuer->value,
            $this->clientId->value ?? '',
        ]);

        return ZitadelServiceTokenSource::cached($this->client, $grant, $this->services, $this->secrets, $owner, $scopes, $resource, $this->proof);
    }

    /**
     * @param list<ZitadelScope> $scopes
     * @param list<ZitadelProjectId> $projects
     * @return list<ZitadelScope>
     */
    private function wanted(array $scopes, array $projects): array
    {
        return $projects === [] ? $scopes : [...$scopes, ...$this->dialect->scopes(null, null, $projects)];
    }
}
