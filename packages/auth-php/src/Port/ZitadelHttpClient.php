<?php

declare(strict_types=1);

namespace Zitadel\Auth\Port;

use Psr\Http\Client\ClientInterface;
use Psr\Http\Message\RequestFactoryInterface;
use Psr\Http\Message\ResponseFactoryInterface;
use Psr\Http\Message\StreamFactoryInterface;
use Psr\Http\Message\UriFactoryInterface;

/**
 * The PSR-18 client and the PSR-17 factories of the application.
 *
 * The client must not follow redirects and must have a time limit.
 */
final readonly class ZitadelHttpClient
{
    public function __construct(
        public ClientInterface $client,
        public RequestFactoryInterface $requestFactory,
        public ResponseFactoryInterface $responseFactory,
        public StreamFactoryInterface $streamFactory,
        public UriFactoryInterface $uriFactory,
    ) {}

    public static function from(
        ClientInterface $client,
        RequestFactoryInterface&ResponseFactoryInterface&StreamFactoryInterface&UriFactoryInterface $factory,
    ): self {
        return new self($client, $factory, $factory, $factory, $factory);
    }
}
