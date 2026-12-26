<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Psr\Http\Client\ClientExceptionInterface;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Port\ZitadelHttp;

/**
 * The one way out: it checks the address, sends, refuses redirects and limits the answer.
 *
 * The time limit and the redirect policy belong to the PSR-18 client of the application.
 *
 * @internal
 */
final readonly class Transport
{
    private const int MAX_BYTES = 1_048_576;

    /** @var \Closure(string): list<string> */
    private \Closure $resolve;

    /**
     * @param list<string> $trustedHosts the issuer host and the hosts allowed to be private
     * @param (\Closure(string): list<string>)|null $resolve gives the addresses of a host name
     */
    public function __construct(
        public ZitadelHttp $http,
        private array $trustedHosts = [],
        ?\Closure $resolve = null,
    ) {
        $this->resolve = $resolve ?? static function (string $host): array {
            $records = @dns_get_record($host, DNS_A | DNS_AAAA);
            $addresses = [];
            foreach ($records === false ? [] : $records as $record) {
                $address = $record['ip'] ?? $record['ipv6'] ?? null;
                if (is_string($address)) {
                    $addresses[] = $address;
                }
            }

            return $addresses;
        };
    }

    /**
     * @return array{int, string, ResponseInterface} status, body and the response
     * @throws ZitadelServerUnavailableException on a network failure, 429 or 5xx
     * @throws ZitadelServerRefusedException on a refused address, a redirect or a too long answer
     */
    public function send(RequestInterface $request): array
    {
        $this->check($request->getUri()->getScheme(), $request->getUri()->getHost());
        try {
            $response = $this->http->client->sendRequest($request);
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
        $body = '';
        while (!$stream->eof() && strlen($body) <= self::MAX_BYTES) {
            $body .= $stream->read(8192);
        }
        if (strlen($body) > self::MAX_BYTES) {
            throw new ZitadelServerRefusedException('The answer of the server is too long.');
        }

        return [$status, $body, $response];
    }

    private function check(string $scheme, string $host): void
    {
        if (in_array($host, $this->trustedHosts, true)) {
            return;
        }
        if ($scheme !== 'https') {
            throw new ZitadelServerRefusedException('An address from the server does not use https.');
        }
        $literal = trim($host, '[]');
        $addresses = filter_var($literal, FILTER_VALIDATE_IP) !== false ? [$literal] : ($this->resolve)($host);
        foreach ($addresses as $address) {
            if (!Address::isPublic($address)) {
                throw new ZitadelServerRefusedException('An address from the server is not public.');
            }
        }
        if ($addresses === []) {
            throw new ZitadelServerUnavailableException('A server name cannot be resolved.');
        }
    }
}
