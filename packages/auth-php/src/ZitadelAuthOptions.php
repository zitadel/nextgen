<?php

declare(strict_types=1);

namespace Zitadel\Auth;

use Psr\Clock\ClockInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Log\LoggerInterface;
use Psr\Log\NullLogger;
use Random\CryptoSafeEngine;
use Random\Engine\Secure;
use Zitadel\Auth\Authorize\ZitadelAuthorizeStepInterface;
use Zitadel\Auth\Credential\ZitadelCredentialInterface;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Dialect\ZitadelV5Dialect;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Jose\ZitadelAlgorithmInterface;
use Zitadel\Auth\Jose\ZitadelPublicKey;
use Zitadel\Auth\Jose\ZitadelSignerInterface;
use Zitadel\Auth\Login\ZitadelLoginHookInterface;
use Zitadel\Auth\Logout\ZitadelLogoutReceiverInterface;
use Zitadel\Auth\Metadata\ZitadelServerMetadata;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelLockerInterface;
use Zitadel\Auth\Proof\ZitadelProofSenderInterface;
use Zitadel\Auth\Session\ZitadelUserSessionSourceInterface;

/**
 * The replaceable parts, with their defaults.
 */
final readonly class ZitadelAuthOptions
{
    /**
     * @param ZitadelUserSessionSourceInterface|null $sessionSource the encrypted cookie by default
     * @param ZitadelCredentialInterface|null $credential from the client secret by default, else public
     * @param list<ZitadelAlgorithmInterface> $algorithms the standard ones when empty
     * @param list<ZitadelAuthorizeStepInterface> $authorizeSteps
     * @param list<ZitadelLoginHookInterface> $loginHooks
     * @param list<string> $mfaAcrValues
     * @param ZitadelDialectInterface $dialect the scopes and claims: Nextgen by default, and
     *                                        `new ZitadelV4Dialect()` for ZITADEL v4
     * @param list<string> $allowedPrivateHosts hosts that can have a private address, also when a
     *                                          remote document names them
     * @param ZitadelTokenVerifierInterface|null $tokenVerifier checks the access tokens of `guards->reject()`
     * @param ZitadelServerMetadata|null $serverMetadata the addresses of the server, without discovery
     * @param ZitadelProofSenderInterface|null $proofSender adds a proof, such as an HTTP message
     *                                                      signature, to each call with a token
     * @param array<string, ZitadelLogoutReceiverInterface>|null $logoutReceivers by the path below
     *                                       `/auth/`; back-channel logout with a session index when null
     * @param ZitadelGuardInterface|null $defaultGuard the guard of `defaultGuard()`; the login guard
     * @param list<ZitadelPublicKey> $signingKeys the keys of the server, which are then never fetched
     * @param ZitadelSignerInterface|null $dpop an ES256 or EdDSA key: token, introspection and
     *                                          revocation requests and authorized clients then send
     *                                          DPoP proofs, and the tokens are bound to it. It cannot be set together with `proofSender`
     * @param (\Closure(ServerRequestInterface): ?string)|null $clientAddress the address that the
     *                                       hosted proxy sends on for a request; `REMOTE_ADDR` when null
     * @param list<string> $consentOrigins origins, such as `https://consent.example.com`, besides the
     *                                     login server's, whose consent links an MCP server may offer
     */
    public function __construct(
        public ?ZitadelUserSessionSourceInterface $sessionSource = null,
        public ?ZitadelCredentialInterface $credential = null,
        public ZitadelLockerInterface $locker = new ZitadelFileLocker(),
        public ClockInterface $clock = new Internal\SystemClock(),
        public CryptoSafeEngine $random = new Secure(),
        public LoggerInterface $logger = new NullLogger(),
        public ZitadelDialectInterface $dialect = new ZitadelV5Dialect(),
        public ?ZitadelDeciderInterface $decider = null,
        public array $algorithms = [],
        public array $authorizeSteps = [],
        public array $loginHooks = [],
        public array $mfaAcrValues = ['mfa'],
        public array $allowedPrivateHosts = [],
        public ?ZitadelTokenVerifierInterface $tokenVerifier = null,
        public ?ZitadelServerMetadata $serverMetadata = null,
        public ?ZitadelProofSenderInterface $proofSender = null,
        public ?array $logoutReceivers = null,
        public ?ZitadelGuardInterface $defaultGuard = null,
        public array $signingKeys = [],
        public ?ZitadelSignerInterface $dpop = null,
        public ?\Closure $clientAddress = null,
        public array $consentOrigins = [],
    ) {}
}
