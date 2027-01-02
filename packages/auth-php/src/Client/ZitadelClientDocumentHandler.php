<?php

declare(strict_types=1);

namespace Zitadel\Auth\Client;

use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Port\ZitadelHttpClient;

/**
 * Serves a Client ID Metadata Document.
 */
final readonly class ZitadelClientDocumentHandler implements RequestHandlerInterface
{
    public function __construct(private ZitadelClientDocument $document, private ZitadelHttpClient $http) {}

    #[\Override]
    public function handle(ServerRequestInterface $request): ResponseInterface
    {
        if (!in_array($request->getMethod(), ['GET', 'HEAD'], true)) {
            return $this->http->responseFactory->createResponse(405)->withHeader('Allow', 'GET, HEAD');
        }

        return $this->http->responseFactory->createResponse(200)
            ->withHeader('Content-Type', 'application/json')
            ->withHeader('Cache-Control', 'public, max-age=' . $this->document->cacheSeconds)
            ->withBody($this->http->streamFactory->createStream(Json::encode($this->document->jsonSerialize())));
    }
}
