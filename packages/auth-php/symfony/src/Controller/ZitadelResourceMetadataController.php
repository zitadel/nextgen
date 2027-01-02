<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Controller;

use Nyholm\Psr7\Factory\Psr17Factory;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Symfony\Component\HttpKernel\Exception\NotFoundHttpException;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;

/**
 * The protected resource metadata (RFC 9728) of the APIs in `zitadel.resources`.
 *
 * @internal
 */
final readonly class ZitadelResourceMetadataController
{
    /** @param list<ZitadelProtectedResource> $resources */
    public function __construct(
        private array $resources,
        private ZitadelRequestAdapter $adapter,
        private Psr17Factory $factory,
    ) {}

    public function __invoke(Request $request): Response
    {
        $resource = array_find(
            $this->resources,
            static fn(ZitadelProtectedResource $r): bool => new \Uri\Rfc3986\Uri($r->metadataUrl)->getRawPath() === $request->getPathInfo(),
        ) ?? throw new NotFoundHttpException();

        return $this->adapter->toSymfony($resource->document()->toResponse($this->factory, $this->factory));
    }
}
