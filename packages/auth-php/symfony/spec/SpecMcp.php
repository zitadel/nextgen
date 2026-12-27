<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Spec;

use Mcp\Server\Capability\Registry;
use Mcp\Server\Server;
use Mcp\Server\Session\InMemorySessionStore;
use Mcp\Server\Transport\StreamableHttpTransport;
use Nyholm\Psr7\Factory\Psr17Factory;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Policy\ZitadelMcpEndpoint;
use Zitadel\Auth\Symfony\Mcp\ZitadelMcpEndpointFactory;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;

/** An MCP server of an application, behind the endpoint. */
final class SpecMcp
{
    private readonly Registry $registry;

    private ?ZitadelMcpEndpoint $endpoint = null;

    public function __construct(
        private readonly ZitadelMcpEndpointFactory $endpoints,
        private readonly ZitadelRequestAdapter $adapter,
    ) {
        $this->registry = new Registry();
    }

    public function handle(Request $request): Response
    {
        $server = Server::builder()
            ->setServerInfo('spec', '1')
            ->setRegistry($this->registry)
            ->setSession(new InMemorySessionStore())
            ->build();
        $factory = new Psr17Factory();
        $transport = new StreamableHttpTransport(
            $this->adapter->toPsrWithBody($request),
            $factory,
            $factory,
            middleware: [$this->endpoint()],
        );

        return $this->adapter->toSymfony($server->run($transport));
    }

    public function metadata(Request $request): Response
    {
        return $this->adapter->toSymfony($this->endpoint()->metadata()->handle($this->adapter->toPsr($request)));
    }

    /** @param array<string, mixed> $params */
    public static function call(Browser $browser, string $method, array $params, ?string $token = null, ?string $origin = null): Response
    {
        $server = ['CONTENT_TYPE' => 'application/json', 'HTTP_ACCEPT' => 'application/json, text/event-stream'];
        if ($token !== null) {
            $server['HTTP_AUTHORIZATION'] = 'Bearer ' . $token;
        }

        if ($origin !== null) {
            $server['HTTP_ORIGIN'] = $origin;
        }

        return $browser->send('POST', '/mcp', $server, content: json_encode(
            ['jsonrpc' => '2.0', 'id' => 1, 'method' => $method, 'params' => $params],
            JSON_THROW_ON_ERROR,
        ));
    }

    private function endpoint(): ZitadelMcpEndpoint
    {
        return $this->endpoint ??= $this->endpoints->create($this->registry, 'http://localhost/mcp', audiences: [new ZitadelAudience('test-client')]);
    }
}
