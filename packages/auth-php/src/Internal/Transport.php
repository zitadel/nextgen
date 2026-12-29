<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Psr\Http\Client\ClientExceptionInterface;
use Psr\Http\Client\ClientInterface;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Port\ZitadelHttpClient;

/**
 * The one way out: it checks the address, sends, refuses redirects and limits the answer.
 *
 * A host that is not trusted is reached by `PinnedClient`. The time limit and the redirect policy
 * of a trusted host belong to the PSR-18 client of the application, unless the transport is
 * `bounded`.
 *
 * @internal
 */
final readonly class Transport
{
    private const int MAX_BYTES = 1_048_576;

    /** The time that the whole answer of a host that is not trusted can take. */
    private const float TIMEOUT_SECONDS = 30.0;

    private ClientInterface $pinned;

    /**
     * @param list<string> $trustedHosts the issuer host and the hosts allowed to be private; only
     *                                  they are reached with the client of the application
     * @param (\Closure(string): list<string>)|null $resolve gives the addresses of a host name
     * @param (\Closure(RequestInterface, string): ResponseInterface)|null $connect sends a request
     *                                  to a checked address
     * @param bool $bounded whether the total time limit holds for a trusted host too, such as for
     *                      one that only wraps the client of a host that is not trusted
     */
    public function __construct(
        public ZitadelHttpClient $http,
        private array $trustedHosts = [],
        ?\Closure $resolve = null,
        ?\Closure $connect = null,
        private float $timeout = self::TIMEOUT_SECONDS,
        private bool $bounded = false,
    ) {
        $this->pinned = new PinnedClient($http, $resolve, $connect);
    }

    public function trusts(string $host): bool
    {
        return in_array($host, $this->trustedHosts, true);
    }

    /** The client that may reach the host. */
    public function client(string $host): ClientInterface
    {
        return $this->trusts($host) ? $this->http->client : $this->pinned;
    }

    /**
     * Sends and gives the answer as it comes, also an error answer and a long stream.
     *
     * @throws ZitadelServerRefusedException on a refused address or a redirect
     */
    public function forward(RequestInterface $request): ResponseInterface
    {
        $response = $this->client($request->getUri()->getHost())->sendRequest($request);
        $status = $response->getStatusCode();
        if ($status >= 300 && $status < 400 && $status !== 304) {
            throw new ZitadelServerRefusedException('The server answered with a redirect.');
        }

        return $response;
    }

    /**
     * @return array{int, string, ResponseInterface} status, body and the response
     * @throws ZitadelServerUnavailableException on a network failure, 429 or 5xx
     * @throws ZitadelServerRefusedException on a refused address, a redirect or a too long answer
     */
    public function send(RequestInterface $request): array
    {
        $host = $request->getUri()->getHost();
        $deadline = $this->trusts($host) && !$this->bounded ? INF : microtime(true) + $this->timeout;
        try {
            $response = $this->client($host)->sendRequest($request);
        } catch (ClientExceptionInterface $e) {
            throw new ZitadelServerUnavailableException('The server cannot be reached.', $e);
        }
        $status = $response->getStatusCode();
        if ($status === 429 || $status >= 500) {
            throw new ZitadelServerUnavailableException('The server is not available.');
        }
        if ($status >= 300 && $status < 400) {
            throw new ZitadelServerRefusedException('The server answered with a redirect.');
        }
        $stream = $response->getBody();
        if ($deadline === INF) {
            $body = '';
            while (!$stream->eof() && strlen($body) <= self::MAX_BYTES) {
                $body .= $stream->read(8192);
            }
        } else {
            $body = self::readBefore($stream->detach(), $deadline);
        }
        if (strlen($body) > self::MAX_BYTES) {
            throw new ZitadelServerRefusedException('The answer of the server is too long.');
        }

        return [$status, $body, $response];
    }

    /**
     * Reads without blocking: a blocking read of a chunked answer waits until it has a whole
     * buffer, so a server that sends little by little would pass the deadline.
     *
     * @param resource|null $source
     * @throws ZitadelServerUnavailableException
     */
    private static function readBefore($source, float $deadline): string
    {
        if ($source === null) {
            throw new ZitadelServerUnavailableException('The server sent no answer.');
        }
        stream_set_blocking($source, false);
        $body = '';
        while (!feof($source) && strlen($body) <= self::MAX_BYTES) {
            if (microtime(true) >= $deadline) {
                fclose($source);
                throw new ZitadelServerUnavailableException('The server answers too slowly.');
            }
            $part = (string) fread($source, 8192);
            if ($part === '') {
                usleep(1000);
            }
            $body .= $part;
        }
        fclose($source);

        return $body;
    }
}
