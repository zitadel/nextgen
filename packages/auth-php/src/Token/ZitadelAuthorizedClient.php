<?php

declare(strict_types=1);

namespace Zitadel\Auth\Token;

use Psr\Http\Client\ClientInterface;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Internal\Address;
use Zitadel\Auth\Internal\ProofSource;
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
        if (in_array(self::origin($uri->getScheme(), $uri->getHost(), $uri->getPort()), $this->origins, true)) {
            if ($uri->getScheme() !== 'https' && !Address::isLoopback($uri->getHost())) {
                throw new ZitadelConfigInvalidException('origins', 'must use https, or http on loopback');
            }
            $token = $this->source->token();
            $request = $request->withHeader('Authorization', 'Bearer ' . $token->reveal());
            // The proof signs the request with its token, so it comes last.
            $request = $this->proof?->prove($request, $token) ?? $request;
        }

        return $this->client->sendRequest($request);
    }

    private static function origin(string $scheme, string $host, ?int $port): string
    {
        $scheme = strtolower($scheme);

        return $scheme . '://' . strtolower($host) . ':' . ($port ?? ($scheme === 'https' ? 443 : 80));
    }
}
