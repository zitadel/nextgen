<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

use Nyholm\Psr7\Response;
use Psr\Http\Client\ClientInterface;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Metadata\ZitadelServerMetadata;

/**
 * A server that answers with what a closure says, and records the requests.
 */
final class DpopServer implements ClientInterface
{
    /** @var list<RequestInterface> */
    public private(set) array $requests = [];

    /** @param \Closure(RequestInterface): ResponseInterface $answer */
    public function __construct(public \Closure $answer) {}

    #[\Override]
    public function sendRequest(RequestInterface $request): ResponseInterface
    {
        $this->requests[] = $request;

        return ($this->answer)($request);
    }

    /** The claims of the proof of a request. */
    public static function proof(RequestInterface $request): ZitadelClaims
    {
        return ZitadelJwt::parse($request->getHeaderLine('DPoP'))->claims;
    }

    /**
     * @param array<string, mixed> $body
     * @param array<string, string> $headers
     */
    public static function json(array $body, int $status = 200, array $headers = []): ResponseInterface
    {
        return new Response($status, $headers, json_encode((object) $body, JSON_THROW_ON_ERROR));
    }

    /** @param list<string> $algorithms */
    public static function metadata(ZitadelIssuer $issuer, array $algorithms = ['ES256']): ZitadelServerMetadata
    {
        return ZitadelServerMetadata::fromArray($issuer, [
            'issuer' => $issuer->value,
            'authorization_endpoint' => $issuer->value . '/authorize',
            'token_endpoint' => $issuer->value . '/token',
            'introspection_endpoint' => $issuer->value . '/introspect',
            'revocation_endpoint' => $issuer->value . '/revoke',
            'jwks_uri' => $issuer->value . '/keys',
            ...($algorithms === [] ? [] : ['dpop_signing_alg_values_supported' => $algorithms]),
        ]);
    }
}
