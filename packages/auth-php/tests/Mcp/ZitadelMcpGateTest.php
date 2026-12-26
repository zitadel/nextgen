<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use Mcp\Schema\Prompt;
use Mcp\Schema\Request\CallToolRequest;
use Mcp\Schema\ResourceDefinition;
use Mcp\Schema\ResourceTemplate;
use Mcp\Schema\Tool;
use Mcp\Server\Authorization\AccessToken;
use Mcp\Server\Capability\Registry;
use Mcp\Server\RequestContext;
use Mcp\Server\Session\SessionInterface;
use Mcp\Server\Stateless\RequestStateCodec;
use Nyholm\Psr7\Response;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelPermissionMissingException;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Mcp\ZitadelAccess;
use Zitadel\Auth\Mcp\ZitadelCoazEvaluatorInterface;
use Zitadel\Auth\Mcp\ZitadelLoginRule;
use Zitadel\Auth\Mcp\ZitadelMcpGate;
use Zitadel\Auth\Mcp\ZitadelTeamRule;
use Zitadel\Auth\Mcp\ZitadelUrlQuestion;
use Zitadel\Auth\Permission\ZitadelAnswer;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\Vectors;

final class ZitadelMcpGateTest extends AuthTestCase
{
    private const string URL = 'https://mcp.example.com/mcp';

    public function testLetsAGoodTokenThroughWithTheSameBytes(): void
    {
        $seen = null;
        $response = $this->gate()->process($this->call('open', []), $this->handler($seen));

        self::assertSame(200, $response->getStatusCode());
        self::assertInstanceOf(ServerRequestInterface::class, $seen);
        self::assertSame('{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"open","arguments":[]}}', (string) $seen->getBody());
        $token = $seen->getAttribute(AccessToken::class);
        self::assertInstanceOf(AccessToken::class, $token);
        self::assertSame('u', $token->getSubject());
    }

    /**
     * @param array<string, mixed> $arguments
     * @param array<string, mixed> $claims
     */
    #[DataProvider('refused')]
    public function testRefusesBeforeTheServerRuns(string $tool, array $arguments, array $claims, int $status): void
    {
        $seen = null;
        $response = $this->gate()->process($this->call($tool, $arguments, $claims), $this->handler($seen));

        self::assertSame($status, $response->getStatusCode());
        self::assertNull($seen);
    }

    /** @return iterable<string, array{string, array<string, mixed>, array<string, mixed>, int}> */
    public static function refused(): iterable
    {
        yield 'another audience' => ['open', [], ['aud' => 'https://other.test'], 401];
        yield 'unknown tool' => ['nope', [], [], 403];
        yield 'missing scope' => ['scoped', [], ['scope' => 'x'], 403];
        yield 'missing role' => ['roled', [], [], 403];
        yield 'another team' => ['teamed', ['teamId' => 'other'], ['urn:zitadel:iam:user:resourceowner:id' => 't'], 403];
        yield 'weak login' => ['strong', [], [], 401];
        yield 'broken rule' => ['broken', [], [], 500];
    }

    public function testChallengesACallerWithoutToken(): void
    {
        $seen = null;
        $response = $this->gate()->process($this->message('{"method":"tools/list","id":1}'), $this->handler($seen));

        self::assertSame(401, $response->getStatusCode());
        self::assertSame(
            'Bearer resource_metadata="https://mcp.example.com/.well-known/oauth-protected-resource/mcp"',
            $response->getHeaderLine('WWW-Authenticate'),
        );
    }

    public function testListsAndCallsPublicEntriesWithoutTokenOnlyWhenAllowed(): void
    {
        $seen = null;
        $gate = $this->gate(listing: true);

        self::assertSame(200, $gate->process($this->message('{"method":"tools/list","id":1}'), $this->handler($seen))->getStatusCode());
        self::assertSame(200, $gate->process($this->message('{"method":"tools/call","params":{"name":"public"},"id":1}'), $this->handler($seen))->getStatusCode());
        self::assertSame(401, $gate->process($this->message('{"method":"tools/call","params":{"name":"open"},"id":1}'), $this->handler($seen))->getStatusCode());
    }

    #[DataProvider('badMessages')]
    public function testRefusesABadRequest(string $body, string $host, int $status): void
    {
        $seen = null;
        $response = $this->gate()->process($this->message($body)->withHeader('Host', $host), $this->handler($seen));

        self::assertSame($status, $response->getStatusCode());
        self::assertNull($seen);
    }

    /** @return iterable<string, array{string, string, int}> */
    public static function badMessages(): iterable
    {
        yield 'batch' => ['[{"method":"ping"}]', 'mcp.example.com', 400];
        yield 'not json' => ['x', 'mcp.example.com', 400];
        yield 'too long' => ['{"a":"' . str_repeat('a', 70_000) . '"}', 'mcp.example.com', 413];
        yield 'another host' => ['{}', 'evil.test', 421];
    }

    public function testAcceptsTheSameHostTwice(): void
    {
        $seen = null;
        $request = $this->message('{}')->withHeader('Host', ['mcp.example.com', 'mcp.example.com']);

        self::assertNotSame(421, $this->gate()->process($request, $this->handler($seen))->getStatusCode());
    }

    public function testAsksThePolicyDecisionPointAndFailsClosed(): void
    {
        $seen = null;
        $deny = new class implements ZitadelCoazEvaluatorInterface {
            public function evaluate(array $questions): array
            {
                return [new ZitadelAnswer(false)];
            }
        };
        $response = $this->gate(coaz: $deny)->process($this->call('open', []), $this->handler($seen));

        self::assertStringContainsString('"code":-32001', (string) $response->getBody());
        self::assertNull($seen);
    }

    public function testServesItsDocuments(): void
    {
        $gate = $this->gate();
        $metadata = (string) $gate->metadata()->handle($this->request())->getBody();

        self::assertStringContainsString('"resource":"' . self::URL . '"', $metadata);
        self::assertStringContainsString('"scopes_supported":["todos:delete"]', $metadata);
        self::assertStringContainsString('"token_endpoint"', (string) $gate->serverMetadata()->handle($this->request())->getBody());
        self::assertStringContainsString('/mcp/server-card', (string) $gate->aiCatalog()->handle($this->request())->getBody());
        self::assertSame(405, $gate->metadata()->handle($this->request(method: 'POST'))->getStatusCode());
    }

    private function gate(bool $listing = false, ?ZitadelCoazEvaluatorInterface $coaz = null): ZitadelMcpGate
    {
        $registry = new Registry();
        $tools = [
            'open' => [],
            'public' => [ZitadelAccess::KEY => new ZitadelAccess(public: true)],
            'scoped' => [ZitadelAccess::KEY => new ZitadelAccess(['todos:delete'])],
            'roled' => [ZitadelAccess::KEY => new ZitadelAccess(roles: ['admin'])],
            'teamed' => [ZitadelAccess::KEY => new ZitadelAccess(team: new ZitadelTeamRule('teamId'))],
            'strong' => [ZitadelAccess::KEY => new ZitadelAccess(login: new ZitadelLoginRule(mfa: true))],
            'broken' => [ZitadelAccess::KEY => ['rolez' => []]],
        ];
        foreach ($tools as $name => $meta) {
            $registry->registerTool(
                new Tool($name, null, ['type' => 'object', 'properties' => [], 'required' => null], null, null, meta: $meta === [] ? null : $meta),
                static fn(): string => '',
            );
        }
        // The broken rule would also break the discovery document.
        $registry->unregisterTool('broken');
        $broken = new Tool('broken', null, ['type' => 'object', 'properties' => [], 'required' => null], null, null, meta: $tools['broken']);
        if ($this->name() === 'testRefusesBeforeTheServerRuns') {
            $registry->registerTool($broken, static fn(): string => '');
        }

        return new ZitadelMcpGate($this->auth(), $registry, new ZitadelResourceUrl(self::URL), anonymousListing: $listing, bodyLimit: 65_536, coaz: $coaz);
    }

    private function message(string $body): ServerRequestInterface
    {
        return $this->request(method: 'POST')
            ->withHeader('Host', 'mcp.example.com')
            ->withBody($this->factory->createStream($body));
    }

    /**
     * @param array<string, mixed> $arguments
     * @param array<string, mixed> $claims
     */
    private function call(string $tool, array $arguments, array $claims = []): ServerRequestInterface
    {
        $now = $this->clock->now()->getTimestamp();
        $token = $this->issuer->sign([...['aud' => self::URL, 'sub' => 'u', 'auth_time' => $now, 'scope' => 'x'], ...$claims], $now);
        $body = json_encode(['jsonrpc' => '2.0', 'id' => 1, 'method' => 'tools/call', 'params' => ['name' => $tool, 'arguments' => $arguments]], JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES);

        return $this->message($body)->withHeader('Authorization', 'Bearer ' . $token);
    }

    private function handler(?ServerRequestInterface &$seen): RequestHandlerInterface
    {
        return new class ($seen) implements RequestHandlerInterface {
            public function __construct(private ?ServerRequestInterface &$seen) {}

            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                $this->seen = $request;

                return new Response();
            }
        };
    }

    public function testAsksTheUserOnAPageAndAcceptsTheAnswerOnce(): void
    {
        $gate = $this->gate();
        $context = $this->context('u');
        $question = new ZitadelUrlQuestion('/confirm', 'Confirm the deletion.');
        self::assertSame('u', $gate->caller($context)?->id->value);

        $asked = $gate->askUrl($context, $question);
        self::assertFalse($asked->answered);
        $json = json_encode($asked->result(), JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES);
        self::assertSame(1, preg_match('#https://mcp\.example\.com/confirm\?question=([A-Za-z0-9_-]+)#', $json, $match));
        $page = $this->request(query: ['question' => $match[1] ?? '']);

        try {
            $gate->urlAnswer($page->withAttribute(ZitadelUserSession::class, $this->session('other')));
            self::fail('Another user completed the question.');
        } catch (ZitadelPermissionMissingException) {
        }
        $gate->urlAnswer($page->withAttribute(ZitadelUserSession::class, $this->session('u')))->complete();
        self::assertTrue($gate->askUrl($context, $question)->answered);
        self::assertFalse($gate->askUrl($context, $question)->answered);
    }

    public function testRefusesAQuestionThatItDidNotMake(): void
    {
        $this->expectException(ZitadelCallbackInvalidException::class);

        $this->gate()->urlAnswer($this->request(query: ['question' => 'forged']));
    }

    private function context(string $user): RequestContext
    {
        $token = new AccessToken([], ['sub' => $user]);
        $codec = new RequestStateCodec(str_repeat('s', 32));
        $session = self::createStub(SessionInterface::class);
        $session->method('get')->willReturnCallback(static fn(string $key): mixed => match ($key) {
            AccessToken::class => $token,
            RequestStateCodec::class => $codec,
            default => null,
        });

        return new RequestContext($session, new CallToolRequest('open', ['b' => 1])->withId(1));
    }

    private function session(string $user): ZitadelUserSession
    {
        return new ZitadelUserSession(
            new ZitadelSessionId('s'),
            new ZitadelUserId($user),
            new ZitadelTokenSet(new ZitadelAccessToken('a')),
            0,
            0,
            $this->clock,
        );
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function shared(): iterable
    {
        return Vectors::cases('mcp');
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('shared')]
    public function testAnswersAsTheSharedVectors(array $case): void
    {
        $file = Vectors::file('mcp');
        $registry = new Registry();
        $meta = static function (mixed $rule): ?array {
            return $rule === null ? null : [ZitadelAccess::KEY => $rule];
        };
        foreach (Json::map($file['rules']) ?? [] as $name => $rule) {
            $registry->registerTool(new Tool($name, null, ['type' => 'object', 'properties' => [], 'required' => null], null, null, meta: $meta($rule)), static fn(): string => '');
        }
        foreach (Json::map($file['resources']) ?? [] as $uri => $rule) {
            $registry->registerResource(new ResourceDefinition($uri, 'secret', meta: $meta($rule)), static fn(): string => '');
        }
        foreach (Json::map($file['prompts']) ?? [] as $name => $rule) {
            $registry->registerPrompt(new Prompt($name, meta: $meta($rule)), static fn(): string => '');
        }
        foreach (Json::map($file['resourceTemplates']) ?? [] as $uri => $rule) {
            $registry->registerResourceTemplate(new ResourceTemplate($uri, 'item', meta: $meta($rule)), static fn(): string => '');
        }
        $gate = new ZitadelMcpGate($this->auth(), $registry, new ZitadelResourceUrl(self::URL), anonymousListing: true, bodyLimit: 65_536);
        $body = match (true) {
            isset($case['request']) => Vectors::text($case['request']),
            isset($case['requestBase64']) => (string) base64_decode(Vectors::text($case['requestBase64']), true),
            default => json_encode($case['body'], JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES),
        };
        // An empty object stays an object.
        $body = str_replace('"arguments":[]', '"arguments":{}', $body);
        $request = $this->message($body);
        if ($case['caller'] !== null) {
            $caller = Json::map((Json::map($file['callers']) ?? [])[Vectors::text($case['caller'])] ?? null) ?? [];
            $now = $this->clock->now()->getTimestamp();
            $team = Vectors::text($caller['team']);
            $roles = [];
            foreach (Json::strings($caller['roles']) as $role) {
                $roles[$role] = [$team => $team];
            }
            $request = $request->withHeader('Authorization', 'Bearer ' . $this->issuer->sign([
                'aud' => self::URL,
                'sub' => Vectors::text($case['caller']),
                'auth_time' => $now,
                'amr' => ($caller['mfa'] ?? false) === true ? ['pwd', 'mfa'] : ['pwd'],
                'scope' => implode(' ', Json::strings($caller['scopes'])),
                'urn:zitadel:iam:user:resourceowner:id' => $team,
                ...($roles === [] ? [] : ['urn:zitadel:iam:org:project:roles' => $roles]),
            ], $now));
        }
        $seen = null;
        $tools = implode(' ', array_keys(Json::map($file['rules']) ?? []));
        $handler = new readonly class ($tools) implements RequestHandlerInterface {
            public function __construct(private string $tools) {}

            #[\Override]
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                return new Response(200, [], $this->tools);
            }
        };
        $response = $gate->process($request, $handler);

        self::assertSame($case['status'], $response->getStatusCode());
        if (isset($case['contains'])) {
            self::assertStringContainsString(Vectors::text($case['contains']), $response->getHeaderLine('WWW-Authenticate') . $response->getBody());
        }
    }

    public function testRefusesEveryMalformedRuleOfTheSharedVectors(): void
    {
        $rules = Vectors::file('mcp')['malformedRules'] ?? null;
        self::assertIsArray($rules);
        foreach ($rules as $rule) {
            try {
                ZitadelAccess::fromMeta($rule);
                self::fail('The rule was read: ' . json_encode($rule, JSON_THROW_ON_ERROR));
            } catch (\Zitadel\Auth\Failure\ZitadelConfigInvalidException) {
            }
        }
    }
}
