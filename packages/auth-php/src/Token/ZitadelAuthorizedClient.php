<?php

declare(strict_types=1);

namespace Zitadel\Auth\Token;

use Psr\Http\Client\ClientInterface;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Failure\ZitadelChallenge;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Internal\Address;
use Zitadel\Auth\Internal\Dpop;
use Zitadel\Auth\Internal\Nonces;
use Zitadel\Auth\Internal\ProofSource;
use Zitadel\Auth\Proof\ZitadelDPoPSender;
use Zitadel\Auth\Proof\ZitadelProofSenderInterface;

/**
 * A PSR-18 client that adds the token, only for the listed origins.
 *
 * The inner client must not follow redirects, or a redirect could carry the token elsewhere.
 */
final readonly class ZitadelAuthorizedClient implements ClientInterface
{
    /** @var list<string> */
    private array $origins;

    private ?ZitadelProofSenderInterface $proof;

    private Nonces $nonces;

    /**
     * @param list<\Uri\Rfc3986\Uri|string> $origins the APIs that may receive the token
     * @param ZitadelProofSenderInterface|null $proof the `proofSender` of the source when null
     */
    public function __construct(
        private ClientInterface $client,
        private ZitadelTokenSourceInterface $source,
        array $origins,
        ?ZitadelProofSenderInterface $proof = null,
    ) {
        $this->proof = $proof ?? ($source instanceof ProofSource ? $source->proofSender() : null);
        $this->nonces = new Nonces();
        $this->origins = array_map(static function (\Uri\Rfc3986\Uri|string $origin): string {
            $uri = is_string($origin) ? new \Uri\Rfc3986\Uri($origin) : $origin;

            return self::origin($uri->getScheme() ?? '', $uri->getHost() ?? '', $uri->getPort());
        }, $origins);
    }

    #[\Override]
    public function sendRequest(RequestInterface $request): ResponseInterface
    {
        $uri = $request->getUri();
        $request = $request->withoutHeader('Authorization');
        $origin = self::origin($uri->getScheme(), $uri->getHost(), $uri->getPort());
        if (!in_array($origin, $this->origins, true)) {
            return $this->client->sendRequest($request);
        }
        if ($uri->getScheme() !== 'https' && !Address::isLoopback($uri->getHost())) {
            throw new ZitadelConfigInvalidException('origins', 'must use https, or http on loopback');
        }
        $token = $this->source->token();
        if ($this->proof instanceof ZitadelDPoPSender) {
            return $this->bound($request, $token, $this->proof, $origin);
        }
        $request = $request->withHeader('Authorization', 'Bearer ' . $token->reveal());
        // The proof signs the request with its token, so it comes last.
        $request = $this->proof?->prove($request, $token) ?? $request;

        return $this->client->sendRequest($request);
    }

    /** A server that asks for its nonce gets the request once more, when its body can be read again. */
    private function bound(
        RequestInterface $request,
        #[\SensitiveParameter]
        ZitadelAccessToken $token,
        ZitadelDPoPSender $sender,
        string $origin,
    ): ResponseInterface {
        $send = function () use ($request, $token, $sender, $origin): ResponseInterface {
            $response = $this->client->sendRequest($sender->prove($request, $token, $this->nonces->get($origin)));
            $this->nonces->keep($origin, $response);

            return $response;
        };
        $body = $request->getBody();
        if ($body->isSeekable()) {
            $body->rewind();
        }
        $response = $send();
        $asked = $response->getStatusCode() === 401 && $response->getHeaderLine(Dpop::NONCE_HEADER) !== ''
            && array_any(
                $response->getHeader('WWW-Authenticate'),
                static fn(string $line): bool => (ZitadelChallenge::fromHeader($line)?->parameters['error'] ?? null) === 'use_dpop_nonce',
            );
        if (!$asked || (!$body->isSeekable() && $body->getSize() !== 0)) {
            return $response;
        }
        if ($body->isSeekable()) {
            $body->rewind();
        }

        return $send();
    }

    private static function origin(string $scheme, string $host, ?int $port): string
    {
        $scheme = strtolower($scheme);

        return $scheme . '://' . strtolower($host) . ':' . ($port ?? ($scheme === 'https' ? 443 : 80));
    }
}
