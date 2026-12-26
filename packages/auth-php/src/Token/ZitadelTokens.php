<?php

declare(strict_types=1);

namespace Zitadel\Auth\Token;

use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelCredentialInterface;
use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Credential\ZitadelTokenRequest;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Grant\ZitadelAssertionGrant;
use Zitadel\Auth\Grant\ZitadelRefreshGrant;
use Zitadel\Auth\Grant\ZitadelServiceGrant;
use Zitadel\Auth\Grant\ZitadelTokenClient;
use Zitadel\Auth\Grant\ZitadelTokenRenewer;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\ProofSource;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Jose\ZitadelSignerInterface;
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
     * @param list<string>|null $trustedHosts hosts that can have a private address
     */
    public function __construct(
        private ZitadelTokenRenewer $renewer,
        private ZitadelTokenClient $client,
        private ZitadelDiscovery $discovery,
        private ZitadelServices $services,
        private array $secrets = [],
        private ?array $trustedHosts = null,
        private ?ZitadelProofSenderInterface $proof = null,
        private ZitadelDialectInterface $dialect = new ZitadelV4Dialect(),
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

    /** Revokes a refresh token at the server (RFC 7009). */
    public function revoke(#[\SensitiveParameter] ZitadelRefreshToken $token): void
    {
        $this->client->post('revocation_endpoint', ['token' => $token->reveal(), 'token_type_hint' => 'refresh_token']);
    }

    /**
     * Tokens without a user for another client than the application (client credentials).
     *
     * @param list<ZitadelScope> $scopes
     */
    public function service(
        ZitadelCredentialInterface $credential,
        array $scopes = [],
        ?ZitadelResourceUrl $resource = null,
    ): ZitadelServiceTokenSource {
        $client = new ZitadelTokenClient($this->services, $this->discovery, $credential, $this->trustedHosts);
        $grant = new ZitadelServiceGrant($scopes, $resource);
        $id = $credential->authenticate(new ZitadelTokenRequest($this->discovery->metadata()->endpoint('token_endpoint'), []))
            ->parameters['client_id'] ?? null;
        $id = is_string($id) ? $id : null;

        // Without the name of the client the token cannot be told apart in a shared cache.
        return $id === null
            ? new ZitadelServiceTokenSource($client, $grant, $this->services->clock, proof: $this->proof)
            : ZitadelServiceTokenSource::cached($client, $grant, $this->services, $this->secrets, $id, $this->proof);
    }

    /**
     * Tokens for a service account that signs assertions (RFC 7523).
     *
     * @param list<ZitadelScope> $scopes
     */
    public function assertion(string $subject, ZitadelSignerInterface $signer, array $scopes = []): ZitadelServiceTokenSource
    {
        return new ZitadelServiceTokenSource(
            $this->client,
            new ZitadelAssertionGrant($signer, new ZitadelUserId($subject), $this->discovery->metadata()->issuer, $this->services->clock, $scopes),
            $this->services->clock,
            proof: $this->proof,
        );
    }
}
