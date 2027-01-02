<?php

declare(strict_types=1);

namespace Zitadel\Auth\Logout;

use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Jose\ZitadelAlgorithmInterface;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Jose\ZitadelKeySet;
use Zitadel\Auth\Port\ZitadelServices;
use Zitadel\Auth\Session\ZitadelSessionIndexInterface;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

/**
 * Ends sessions when ZITADEL sends a logout message (OpenID Connect Back-Channel Logout).
 *
 * @internal
 */
final readonly class ZitadelBackChannelReceiver implements ZitadelLogoutReceiverInterface
{
    private const string EVENT = 'http://schemas.openid.net/event/backchannel-logout';
    private const int MAX_BYTES = 1_048_576;

    /** @param list<ZitadelAlgorithmInterface> $algorithms */
    public function __construct(
        private ZitadelServices $services,
        private ZitadelKeySet $keys,
        private ZitadelSessionIndexInterface $index,
        private ZitadelIssuer $issuer,
        private ZitadelClientId $clientId,
        private array $algorithms,
        private int $leeway = 60,
    ) {}

    #[\Override]
    public function receive(ServerRequestInterface $request): ResponseInterface
    {
        $responses = $this->services->http->responseFactory;
        if ($request->getMethod() !== 'POST') {
            return $responses->createResponse(405)->withHeader('Allow', 'POST')->withHeader('Cache-Control', 'no-store');
        }
        try {
            $this->apply($request);
        } catch (ZitadelAuthException $e) {
            $this->services->logger->warning('A logout message was refused.', ['code' => $e->errorCode->value]);
            // A temporary failure is not the fault of the message, so ZITADEL may try again.
            $status = $e instanceof ZitadelTemporaryException ? 503 : 400;

            return $responses->createResponse($status)->withHeader('Cache-Control', 'no-store');
        }

        return $responses->createResponse(200)->withHeader('Cache-Control', 'no-store');
    }

    private function apply(ServerRequestInterface $request): void
    {
        Telemetry::span(ZitadelAttributes::SPAN_LOGOUT_RECEIVE, [ZitadelAttributes::LOGOUT_KIND => 'back_channel'], function () use ($request): void {
            $this->applyTraced($request);
        });
    }

    private function applyTraced(ServerRequestInterface $request): void
    {
        $body = $request->getParsedBody();
        $token = is_array($body) ? ($body['logout_token'] ?? null) : null;
        if ($token === null) {
            $stream = $request->getBody();
            if ($stream->isSeekable()) {
                $stream->rewind();
            }
            $raw = '';
            while (!$stream->eof() && strlen($raw) <= self::MAX_BYTES) {
                $raw .= $stream->read(8192);
            }
            if (strlen($raw) > self::MAX_BYTES) {
                throw new ZitadelTokenInvalidException('The message is too large.');
            }
            parse_str($raw, $form);
            $token = $form['logout_token'] ?? null;
        }
        if (!is_string($token)) {
            throw new ZitadelTokenInvalidException('The message has no logout token.');
        }
        $jwt = ZitadelJwt::parse($token);
        $type = array_key_exists('typ', $jwt->header) ? $jwt->header['typ'] : 'jwt';
        $type = is_string($type) ? preg_replace('#^application/#', '', strtolower($type)) : null;
        if (!in_array($type, ['jwt', 'logout+jwt'], true)) {
            throw new ZitadelTokenInvalidException('The logout token has the wrong type.');
        }
        $jwt->accepted($this->algorithms);
        $jwt->verifyAny($this->keys->keys($jwt->keyId(), $jwt->algorithm()), $this->algorithms);
        $now = $this->services->clock->now()->getTimestamp();
        $jwt->validate($this->issuer, [new ZitadelAudience($this->clientId->value)], $now, leeway: $this->leeway);
        $claims = $jwt->claims;
        // An array of JSON reads like an object, so the event is read from the token itself.
        $payload = json_decode((string) Base64Url::decode(explode('.', $token)[1] ?? ''));
        $events = $payload instanceof \stdClass ? ($payload->events ?? null) : null;
        $subject = $claims->string('sub');
        $session = $claims->string('sid');
        $id = $claims->string('jti');
        if (
            !$events instanceof \stdClass || !($events->{self::EVENT} ?? null) instanceof \stdClass || $claims->get('nonce') !== null || $claims->time('iat') === null
            || $id === null || ($subject === null && $session === null)
        ) {
            throw new ZitadelTokenInvalidException('The token is not a logout token.');
        }
        // As long as the token is accepted, so that it cannot be sent again.
        $life = max(1, (int) $claims->time('exp') - $now + $this->leeway);
        $key = 'zitadel:replay:logout:' . Base64Url::encode(hash('sha256', $this->issuer->value . "\n" . $id, true));
        $used = $this->services->cache->get($key) !== null;
        Telemetry::lookup('replay', $used);
        if ($used) {
            throw new ZitadelTokenInvalidException('The logout token was used before.');
        }
        $target = new ZitadelLogoutTarget(
            $subject === null || $subject === '' ? null : new ZitadelUserId($subject),
            $session === null || $session === '' ? null : new ZitadelServerSessionId($session),
        );
        try {
            $target->end($this->index);
        } catch (ZitadelAuthException $e) {
            throw $e;
        } catch (\Throwable $e) {
            throw ZitadelStoreUnavailableException::because($e);
        }
        // Marked after the delete, so that a failed delete can be sent again.
        if (!$this->services->cache->addIfAbsent($key, $life)) {
            throw new ZitadelTokenInvalidException('The logout token was used before.');
        }
    }
}
