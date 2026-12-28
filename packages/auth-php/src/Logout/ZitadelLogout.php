<?php

declare(strict_types=1);

namespace Zitadel\Auth\Logout;

use Psr\Http\Message\ServerRequestInterface;
use Random\Randomizer;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Grant\ZitadelRevocation;
use Zitadel\Auth\Grant\ZitadelTokenClient;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Login\ZitadelRedirect;
use Zitadel\Auth\Login\ZitadelReturnTo;
use Zitadel\Auth\Port\ZitadelServices;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelHostedSession;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Session\ZitadelUserSessionSourceInterface;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

/**
 * Logs the user out of the application and of ZITADEL (OpenID Connect RP-Initiated Logout).
 */
final readonly class ZitadelLogout
{
    private const string PURPOSE = 'logout';
    private const int STATE_SECONDS = 600;

    private string $stateName;

    /**
     * @param ZitadelClientId|null $clientId not used by the hosted mode
     * @param string|null $returnUrl the registered address that ZITADEL sends the browser back to
     */
    public function __construct(
        private ZitadelServices $services,
        private ZitadelTokenClient $tokens,
        private ZitadelUserSessionSourceInterface $sessions,
        private ?ZitadelSealer $sealer,
        private ?ZitadelClientId $clientId,
        private ?string $returnUrl = null,
        private string $defaultReturnTo = '/',
        private bool $secure = true,
        private ?ZitadelLogoutReceiverInterface $receiver = null,
        private ?\Uri\Rfc3986\Uri $app = null,
    ) {
        $this->stateName = ($secure ? '__Host-' : '') . 'zitadel-logout';
    }

    /** Ends the session and builds the address that ends it at ZITADEL. */
    public function start(
        ServerRequestInterface $request,
        ZitadelLogoutStartOptions $options = new ZitadelLogoutStartOptions(),
    ): ZitadelRedirect {
        return Telemetry::span(
            ZitadelAttributes::SPAN_LOGOUT_START,
            [ZitadelAttributes::LOGOUT_REVOKE => $options->revokeTokens],
            fn(): ZitadelRedirect => $this->startTraced($request, $options),
        );
    }

    private function startTraced(
        ServerRequestInterface $request,
        ZitadelLogoutStartOptions $options = new ZitadelLogoutStartOptions(),
    ): ZitadelRedirect {
        $origin = $this->returnUrl === null ? $this->app : new \Uri\Rfc3986\Uri($this->returnUrl);
        if ($origin === null && $this->sessions instanceof ZitadelHostedSession) {
            [$scheme, $host] = $this->sessions->origin($request);
            $origin = \Uri\Rfc3986\Uri::parse($scheme . '://' . $host);
        }
        $returnTo = $this->returnTo($options->returnTo, $origin);
        $local = new \Uri\Rfc3986\Uri($returnTo);
        // ZITADEL is asked for no session first: the cookies go also when it does not answer.
        if ($this->sessions instanceof ZitadelHostedSession) {
            return new ZitadelRedirect($local, $this->sessions->signOut($request));
        }
        $session = $this->sessions->load($request);
        if ($session === null) {
            return new ZitadelRedirect($local);
        }
        if ($options->revokeTokens) {
            $this->revoke($session);
        }
        $cookies = $this->sessions->end($session);
        $idToken = $session->tokens->idToken;
        if ($idToken === null) {
            return new ZitadelRedirect($local, $cookies);
        }
        try {
            $address = $this->tokens->metadata()->endpoint('end_session_endpoint');
        } catch (ZitadelAuthException $e) {
            $this->services->logger->warning('The session at ZITADEL was not ended.', ['code' => $e->errorCode->value]);

            return new ZitadelRedirect($local, $cookies);
        }
        $client = $this->clientId ?? throw new ZitadelConfigInvalidException('clientId', 'is required for logout at ZITADEL');
        $query = ['id_token_hint' => $idToken->reveal(), 'client_id' => $client->value];
        $state = Base64Url::encode(new Randomizer($this->services->random)->getBytes(32));
        $query['post_logout_redirect_uri'] = $this->returnUrl
            ?? throw new ZitadelConfigInvalidException('redirectUrl', 'is required for logout at ZITADEL');
        $query['state'] = $state;
        $cookies[] = new ZitadelCookie(
            $this->stateName,
            $this->sealer()->seal(self::PURPOSE, $state . "\n" . $returnTo),
            self::STATE_SECONDS,
            $this->secure,
        );
        $existing = $address->getRawQuery();
        $query = ($existing === null ? '' : $existing . '&') . http_build_query($query, '', '&', PHP_QUERY_RFC3986);

        return new ZitadelRedirect($address->withQuery($query), $cookies);
    }

    /**
     * Checks the answer of ZITADEL and gives the page to show.
     *
     * @throws ZitadelCallbackInvalidException when the answer does not belong to a logout of this browser
     */
    public function finish(ServerRequestInterface $request): ZitadelRedirect
    {
        $value = ZitadelCookie::read($request, $this->stateName);
        $state = $request->getQueryParams()['state'] ?? null;
        try {
            $parts = $value === null ? [] : explode("\n", $this->sealer()->open(self::PURPOSE, $value), 2);
        } catch (ZitadelTokenInvalidException) {
            $parts = [];
        }
        if (count($parts) !== 2 || !is_string($state) || !hash_equals($parts[0], $state)) {
            throw new ZitadelCallbackInvalidException('No logout matches the answer.');
        }

        return new ZitadelRedirect(
            new \Uri\Rfc3986\Uri($this->returnTo($parts[1])),
            [new ZitadelCookie($this->stateName, '', 0, $this->secure)],
        );
    }

    private function sealer(): ZitadelSealer
    {
        return $this->sealer ?? throw new ZitadelConfigInvalidException('secrets', 'is required for logout at ZITADEL');
    }

    private function returnTo(?string $value, ?\Uri\Rfc3986\Uri $origin = null): string
    {
        $path = ($value === null ? null : ZitadelReturnTo::parse($value, $origin)) ?? $this->defaultReturnTo;

        // The last check before the redirect: the path stays on this site.
        return str_starts_with($path, '/') && !str_starts_with($path, '//') && !str_starts_with($path, '/\\') ? $path : $this->defaultReturnTo;
    }

    private function revoke(ZitadelUserSession $session): void
    {
        $revocation = new ZitadelRevocation($this->tokens);
        foreach (array_filter([$session->tokens, ...array_values($session->resources)]) as $set) {
            foreach (array_filter([$set->refreshToken, $set->accessToken]) as $token) {
                try {
                    $revocation->revoke($token);
                } catch (ZitadelAuthException $e) {
                    $this->services->logger->warning('A token was not revoked.', ['code' => $e->errorCode->value]);
                }
            }
        }
    }

    /**
     * The handler of back-channel logout messages. It needs a session source that can find
     * sessions, such as `ZitadelStoredSession`.
     */
    public function backChannel(): ZitadelLogoutReceiverInterface
    {
        return $this->receiver
            ?? throw new ZitadelConfigInvalidException('sessionSource', 'cannot end sessions by user');
    }
}
