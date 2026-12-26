<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use Psr\Http\Client\ClientInterface;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;

/**
 * A PSR-18 client that records every request, passes it to a target and can fail on demand.
 */
final class ZitadelScriptedTransport implements ClientInterface
{
    /** @var list<RequestInterface> */
    public private(set) array $requests = [];

    private int $failures = 0;

    /** @param ClientInterface|(\Closure(RequestInterface): ResponseInterface) $target */
    public function __construct(private readonly ClientInterface|\Closure $target) {}

    /** The next calls fail as if the network is down. */
    public function failNext(int $count): void
    {
        $this->failures = $count;
    }

    #[\Override]
    public function sendRequest(RequestInterface $request): ResponseInterface
    {
        $this->requests[] = $request;
        if ($this->failures > 0) {
            $this->failures--;
            throw new class ('The network is down.') extends \RuntimeException implements \Psr\Http\Client\ClientExceptionInterface {};
        }

        return $this->target instanceof ClientInterface ? $this->target->sendRequest($request) : ($this->target)($request);
    }
}
