<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Psr\Http\Client\ClientInterface;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Port\ZitadelHttp;

/**
 * The client for hosts that a remote document named. It resolves a name once, checks every
 * address and connects to a checked one, so no second lookup can give another address. It uses no
 * proxy and follows no redirect.
 *
 * @internal
 */
final readonly class PinnedClient implements ClientInterface
{
    private const float TIMEOUT_SECONDS = 30.0;

    /** @var \Closure(string): list<string> */
    private \Closure $resolve;

    /** @var \Closure(RequestInterface, string): ResponseInterface */
    private \Closure $connect;

    /**
     * @param (\Closure(string): list<string>)|null $resolve gives the addresses of a host name
     * @param (\Closure(RequestInterface, string): ResponseInterface)|null $connect sends the
     *                                                                     request to the address
     */
    public function __construct(private ZitadelHttp $http, ?\Closure $resolve = null, ?\Closure $connect = null)
    {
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
        $this->connect = $connect ?? $this->open(...);
    }

    #[\Override]
    public function sendRequest(RequestInterface $request): ResponseInterface
    {
        if ($request->getUri()->getScheme() !== 'https') {
            throw new ZitadelServerRefusedException('An address from the server does not use https.');
        }
        $host = $request->getUri()->getHost();
        $literal = trim($host, '[]');
        $addresses = filter_var($literal, FILTER_VALIDATE_IP) !== false ? [$literal] : ($this->resolve)($host);
        foreach ($addresses as $address) {
            if (!Address::isPublic($address)) {
                throw new ZitadelServerRefusedException('An address from the server is not public.');
            }
        }
        $failure = new ZitadelServerUnavailableException('A server name cannot be resolved.');
        foreach ($addresses as $address) {
            try {
                return ($this->connect)($request, $address);
            } catch (ZitadelServerUnavailableException $e) {
                // Only a request that was not sent can go to the next address.
                $failure = $e;
            }
        }
        throw $failure;
    }

    /** Sends over the stream wrapper of PHP, which takes no proxy from the environment. */
    private function open(RequestInterface $request, string $address): ResponseInterface
    {
        $uri = $request->getUri();
        $host = $uri->getHost();
        $port = $uri->getPort() === null ? '' : ':' . $uri->getPort();
        $target = str_contains($address, ':') ? '[' . $address . ']' : $address;
        $path = $uri->getPath() === '' ? '/' : $uri->getPath();
        $query = $uri->getQuery() === '' ? '' : '?' . $uri->getQuery();
        $headers = ['Host: ' . $host . $port, 'Connection: close'];
        foreach (array_keys($request->getHeaders()) as $name) {
            if (!in_array(strtolower((string) $name), ['host', 'connection', 'content-length'], true)) {
                $headers[] = $name . ': ' . $request->getHeaderLine((string) $name);
            }
        }
        $body = (string) $request->getBody();
        if ($body !== '') {
            $headers[] = 'Content-Length: ' . strlen($body);
        }
        $context = stream_context_create([
            'http' => [
                'method' => $request->getMethod(),
                'header' => $headers,
                'content' => $body,
                'protocol_version' => 1.1,
                'follow_location' => 0,
                'ignore_errors' => true,
                'timeout' => self::TIMEOUT_SECONDS,
            ],
            'ssl' => [
                'peer_name' => trim($host, '[]'),
                'verify_peer' => true,
                'verify_peer_name' => true,
            ],
        ]);
        $stream = @fopen('https://' . $target . $port . $path . $query, 'rb', false, $context);
        if ($stream === false) {
            throw new ZitadelServerUnavailableException('The server cannot be reached.');
        }
        $lines = stream_get_meta_data($stream)['wrapper_data'] ?? null;
        $response = null;
        foreach (is_array($lines) ? $lines : [] as $line) {
            if (!is_string($line)) {
                continue;
            }
            if (preg_match('~^HTTP/\S+\s+(\d{3})~', $line, $status) === 1) {
                $response = $this->http->responseFactory->createResponse((int) $status[1]);
            } elseif ($response !== null && str_contains($line, ':')) {
                [$name, $value] = explode(':', $line, 2);
                $response = $response->withAddedHeader($name, trim($value));
            }
        }
        if ($response === null) {
            fclose($stream);
            throw new ZitadelServerUnavailableException('The server sent no answer.');
        }

        return $response->withBody($this->http->streamFactory->createStreamFromResource($stream));
    }
}
