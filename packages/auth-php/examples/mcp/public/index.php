<?php

declare(strict_types=1);

use GuzzleHttp\Client;
use Laminas\HttpHandlerRunner\Emitter\SapiEmitter;
use Mcp\Schema\Tool;
use Mcp\Server\Capability\Registry;
use Mcp\Server\Exception\ToolCallException;
use Mcp\Server\RequestContext;
use Mcp\Server\Server;
use Mcp\Server\Session\FileSessionStore;
use Mcp\Server\Transport\Http\Middleware\CorsMiddleware;
use Mcp\Server\Transport\Http\Middleware\DnsRebindingProtectionMiddleware;
use Mcp\Server\Transport\StreamableHttpTransport;
use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7Server\ServerRequestCreator;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Policy\ZitadelMcpEndpoint;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelPdoCache;
use Zitadel\Auth\ZitadelAuth;

require __DIR__ . '/../vendor/autoload.php';

const RESOURCE = 'http://localhost:3002/mcp';

/** The to-do lists. */
final class Todos
{
    private int $next = 0;

    /** @var array<string, array<string, string>> the titles by the ID of the to-do, by list */
    private array $lists = ['groceries' => ['g1' => 'Buy milk'], 'work' => ['w1' => 'Write the report']];

    /**
     * PHP forgets everything between two requests, so the to-dos are in a file. The file belongs to
     * one server process: a new server starts with the start data again.
     *
     * @param Closure(self): string $change
     */
    public static function with(Closure $change): string
    {
        $file = fopen(sys_get_temp_dir() . '/zitadel-todo-' . getmypid(), 'c+');
        if ($file === false) {
            throw new RuntimeException('The to-do file cannot be opened.');
        }
        flock($file, LOCK_EX);
        $content = stream_get_contents($file);
        $stored = $content === false || $content === '' ? null : unserialize($content, ['allowed_classes' => [self::class]]);
        $todos = $stored instanceof self ? $stored : new self();
        try {
            return $change($todos);
        } finally {
            ftruncate($file, 0);
            rewind($file);
            fwrite($file, serialize($todos));
            fclose($file);
        }
    }

    public function lines(): string
    {
        $lines = [];
        foreach ($this->lists as $list => $titles) {
            foreach ($titles as $id => $title) {
                $lines[] = $list . ' ' . $id . ' ' . $title;
            }
        }

        return implode("\n", $lines);
    }

    public function add(string $list, string $title): string
    {
        if (!isset($this->lists[$list])) {
            throw new ToolCallException('there is no list ' . $list);
        }
        $id = 'todo-' . ++$this->next;
        $this->lists[$list][$id] = $title;

        return 'added ' . $id . ' to ' . $list;
    }

    /** A to-do of another list must not be found. */
    public function delete(string $list, string $id): string
    {
        if (!isset($this->lists[$list][$id])) {
            throw new ToolCallException('to-do ' . $id . ' is not in list ' . $list);
        }
        unset($this->lists[$list][$id]);

        return 'deleted ' . $id . ' from ' . $list;
    }
}

/**
 * The input schema of a tool whose arguments are all strings.
 *
 * @param list<string> $arguments
 * @return array{type: 'object', properties: mixed, required: list<string>}
 */
function schema(array $arguments): array
{
    return [
        'type' => 'object',
        'properties' => $arguments === [] ? new stdClass() : array_map(static fn(): array => ['type' => 'string'], array_flip($arguments)),
        'required' => $arguments,
    ];
}

$env = getenv();
$factory = new Psr17Factory();
$client = new Client(['timeout' => 3, 'allow_redirects' => false]);

$database = new PDO('sqlite:' . sys_get_temp_dir() . '/zitadel-example-mcp.sqlite');
$database->setAttribute(PDO::ATTR_ERRMODE, PDO::ERRMODE_EXCEPTION);
$database->exec('CREATE TABLE IF NOT EXISTS zitadel_cache (cache_key VARCHAR(255) PRIMARY KEY, value TEXT NOT NULL, expires_at BIGINT NOT NULL, owner VARCHAR(255))');
$database->exec('CREATE INDEX IF NOT EXISTS zitadel_cache_owner ON zitadel_cache (owner, expires_at)');

$auth = new ZitadelAuth(
    ZitadelAuthConfig::fromEnv($env),
    ZitadelHttpClient::from($client, $factory),
    new ZitadelPdoCache($database),
);

$registry = new Registry();
$mcp = new ZitadelMcpEndpoint(
    $auth,
    $registry,
    new ZitadelResourceUrl(RESOURCE),
    visibleToEveryone: true,
);

$registry->registerTool(
    new Tool('whoami', title: null, inputSchema: schema([]), description: 'Says who you are.', annotations: null),
    static fn(RequestContext $context): string => $mcp->caller($context)->id->value ?? 'nobody',
);
$registry->registerTool(
    new Tool(
        'list_todos',
        title: null,
        inputSchema: schema([]),
        description: 'Lists the to-dos of all lists.',
        annotations: null,
        meta: \Zitadel\Auth\Policy\scopes('todos:read'),
    ),
    static fn(): string => Todos::with(static fn(Todos $todos): string => $todos->lines()),
);
$registry->registerTool(
    new Tool(
        'add_todo',
        title: null,
        inputSchema: schema(['listId', 'title']),
        description: 'Adds a to-do.',
        annotations: null,
        meta: \Zitadel\Auth\Policy\scopes('todos:write'),
    ),
    static fn(string $listId, string $title): string => Todos::with(
        static fn(Todos $todos): string => $todos->add($listId, $title),
    ),
);
$registry->registerTool(
    new Tool(
        'delete_todo',
        title: null,
        inputSchema: schema(['listId', 'todoId']),
        description: 'Deletes a to-do.',
        annotations: null,
        meta: \Zitadel\Auth\Policy\scopes('todos:delete'),
    ),
    static fn(string $listId, string $todoId): string => Todos::with(
        static fn(Todos $todos): string => $todos->delete($listId, $todoId),
    ),
);

$server = Server::builder()
    ->setServerInfo('todo-demo', '1')
    ->setRegistry($registry)
    ->setSession(new FileSessionStore(sys_get_temp_dir() . '/zitadel-example-mcp'))
    ->build();

$request = new ServerRequestCreator($factory, $factory, $factory, $factory)->fromGlobals();
$request = $request->withHeader('Host', $request->getHeader('Host')[0] ?? '');

$response = match ($request->getUri()->getPath()) {
    '/.well-known/oauth-protected-resource/mcp' => $mcp->metadata()->handle($request),
    '/mcp' => $server->run(new StreamableHttpTransport(
        $request,
        $factory,
        $factory,
        middleware: [
            new CorsMiddleware(),
            new DnsRebindingProtectionMiddleware(['localhost'], responseFactory: $factory, streamFactory: $factory),
            $mcp,
        ],
    )),
    default => $factory->createResponse(404),
};

new SapiEmitter()->emit($response);
