<?php

declare(strict_types=1);

namespace Zitadel\Auth\Spec;

use GuzzleHttp\Client;
use GuzzleHttp\Exception\ConnectException;
use Nyholm\Psr7\ServerRequest;
use Psr\Http\Client\ClientInterface;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Server\RequestHandlerInterface;

/**
 * Sends requests for a registered host to a handler in this process, and every other request
 * over the network.
 */
final class SpecRouter implements ClientInterface
{
    /** @var array<string, RequestHandlerInterface> */
    public array $hosts = [];

    /** @var array<string, RequestHandlerInterface> handlers by the start of the path */
    public array $paths = [];

    /** @var (\Closure(RequestInterface): bool)|null a request that it refuses fails like a lost connection */
    public ?\Closure $allows = null;

    /** @var list<string> the addresses that the strict transport refused */
    public array $refused = [];

    /** @var list<string> the tokens that the login server handed out */
    public array $issued = [];

    private readonly Client $network;

    public function __construct()
    {
        $this->network = new Client(['allow_redirects' => false, 'http_errors' => false, 'timeout' => 30]);
    }

    #[\Override]
    public function sendRequest(RequestInterface $request): ResponseInterface
    {
        if ($this->allows !== null && !($this->allows)($request)) {
            $this->refused[] = (string) $request->getUri();
            throw new ConnectException('The transport does not know this call.', $request);
        }
        $handler = $this->hosts[$request->getUri()->getHost()] ?? null;
        foreach ($this->paths as $start => $one) {
            $handler = str_starts_with($request->getUri()->getPath(), $start) ? $one : $handler;
        }
        if ($handler !== null) {
            return $handler->handle(self::incoming($request));
        }
        $response = $this->network->sendRequest($request);
        if (str_ends_with($request->getUri()->getPath(), '/token')) {
            $this->remember((string) $response->getBody());
            $response->getBody()->rewind();
        }

        return $response;
    }

    public static function incoming(RequestInterface $request): ServerRequest
    {
        $uri = $request->getUri();
        $headers = [];
        foreach ($request->getHeaders() as $name => $values) {
            $headers[(string) $name] = array_values($values);
        }
        $incoming = new ServerRequest($request->getMethod(), $uri, $headers, (string) $request->getBody());
        parse_str($uri->getQuery(), $query);

        return $incoming->withQueryParams($query);
    }

    private function remember(string $body): void
    {
        $answer = json_decode($body, true);
        foreach (['access_token', 'refresh_token', 'id_token'] as $name) {
            $token = is_array($answer) ? ($answer[$name] ?? null) : null;
            if (is_string($token)) {
                $this->issued[] = $token;
            }
        }
    }
}
