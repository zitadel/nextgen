<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Psr\Http\Client\ClientInterface;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Port\ZitadelHttpClient;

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

    private const int MAX_HEAD_BYTES = 65_536;

    /** @var \Closure(string): list<string> */
    private \Closure $resolve;

    /** @var \Closure(RequestInterface, string, float): ResponseInterface */
    private \Closure $connect;

    /**
     * @param (\Closure(string): list<string>)|null $resolve gives the addresses of a host name
     * @param (\Closure(RequestInterface, string): ResponseInterface)|null $connect sends the
     *                                                                     request to the address
     */
    public function __construct(private ZitadelHttpClient $http, ?\Closure $resolve = null, ?\Closure $connect = null)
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
        $deadline = microtime(true) + self::TIMEOUT_SECONDS;
        foreach ($addresses as $address) {
            if (microtime(true) >= $deadline) {
                break;
            }
            try {
                return ($this->connect)($request, $address, $deadline);
            } catch (ZitadelServerUnavailableException $e) {
                // Only a request that was not sent can go to the next address.
                $failure = $e;
            }
        }
        throw $failure;
    }

    /**
     * The head of the answer, read before the deadline. The body stays in the stream.
     *
     * @internal
     *
     * @param resource $stream
     * @return list<string> the status line and the header lines
     * @throws ZitadelServerUnavailableException when the head is late, too long or not there
     */
    public static function head($stream, float $deadline): array
    {
        $lines = [];
        $line = '';
        for ($read = 0; $read < self::MAX_HEAD_BYTES; $read++) {
            $left = $deadline - microtime(true);
            if ($left <= 0) {
                break;
            }
            stream_set_timeout($stream, (int) $left, (int) (fmod($left, 1) * 1_000_000));
            $byte = fgetc($stream);
            if ($byte === false) {
                break;
            }
            if ($byte !== "\n") {
                $line .= $byte;
                continue;
            }
            $line = rtrim($line, "\r");
            if ($line !== '') {
                $lines[] = $line;
                $line = '';
                continue;
            }
            if (preg_match('~^HTTP/\S+\s+1\d\d~', $lines[0] ?? '') !== 1) {
                return $lines;
            }
            $lines = [];
        }
        throw new ZitadelServerUnavailableException('The server sent no answer.');
    }

    /** Sends over a TLS socket of PHP, which takes no proxy from the environment. */
    private function open(RequestInterface $request, string $address, float $deadline): ResponseInterface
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
        if ($body !== '' || in_array($request->getMethod(), ['POST', 'PUT', 'PATCH'], true)) {
            $headers[] = 'Content-Length: ' . strlen($body);
        }
        $context = stream_context_create([
            'ssl' => [
                'peer_name' => trim($host, '[]'),
                'verify_peer' => true,
                'verify_peer_name' => true,
            ],
        ]);
        $stream = @stream_socket_client(
            'tls://' . $target . ($port === '' ? ':443' : $port),
            timeout: max(0.001, $deadline - microtime(true)),
            context: $context,
        );
        if ($stream === false) {
            throw new ZitadelServerUnavailableException('The server cannot be reached.');
        }
        stream_set_timeout($stream, (int) self::TIMEOUT_SECONDS);
        $sent = $request->getMethod() . ' ' . $path . $query . " HTTP/1.1\r\n" . implode("\r\n", $headers) . "\r\n\r\n" . $body;
        if (@fwrite($stream, $sent) !== strlen($sent)) {
            fclose($stream);
            throw new ZitadelServerUnavailableException('The server cannot be reached.');
        }
        $response = null;
        $chunked = false;
        foreach (self::head($stream, $deadline) as $line) {
            if (preg_match('~^HTTP/\S+\s+(\d{3})~', $line, $status) === 1) {
                $response = $this->http->responseFactory->createResponse((int) $status[1]);
            } elseif ($response !== null && str_contains($line, ':')) {
                [$name, $value] = explode(':', $line, 2);
                $response = $response->withAddedHeader($name, trim($value));
                $chunked = $chunked || (strcasecmp($name, 'Transfer-Encoding') === 0 && stripos($value, 'chunked') !== false);
            }
        }
        if ($response === null) {
            fclose($stream);
            throw new ZitadelServerUnavailableException('The server sent no answer.');
        }
        stream_set_timeout($stream, (int) self::TIMEOUT_SECONDS);
        if ($chunked) {
            stream_filter_append($stream, 'dechunk', STREAM_FILTER_READ);
        }

        return $response->withBody($this->http->streamFactory->createStreamFromResource($stream));
    }
}
