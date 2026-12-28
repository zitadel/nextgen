<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Policy;

use Mcp\Schema\Tool;
use Mcp\Server\Capability\Registry;
use Nyholm\Psr7\Response;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\AuthZen\ZitadelCoazEvaluatorInterface;
use Zitadel\Auth\AuthZen\ZitadelEvaluation;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Permission\ZitadelAnswer;
use Zitadel\Auth\Policy\ZitadelCoazEvaluation;
use Zitadel\Auth\Policy\ZitadelCoazResource;
use Zitadel\Auth\Policy\ZitadelMcpEndpoint;
use Zitadel\Auth\Policy\ZitadelPolicy;
use Zitadel\Auth\Tests\McpTestCase;
use Zitadel\Auth\Tests\Vectors;

final class FilterTest extends McpTestCase
{
    #[DataProvider('listsShowWhatTheCallerCanCallCases')]
    public function testListsShowWhatTheCallerCanCall(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function listsShowWhatTheCallerCanCallCases(): iterable
    {
        foreach (self::listings() as $name => $row) {
            yield 'caller: ' . self::named($name, $row) => [static fn(self $t) => $t->listsOnlyWhatTheCallerMayCall(...$row)];
        }
    }

    #[DataProvider('thePolicyFiltersListsCases')]
    public function testThePolicyFiltersLists(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function thePolicyFiltersListsCases(): iterable
    {
        yield 'marked entries before the login' => [static fn(self $t) => $t->showsMarkedEntriesBeforeTheLoginWithADecisionPoint()];
        yield 'a mapping that nothing decides' => [static fn(self $t) => $t->neverListsAMappedEntryThatNothingCanDecide()];
        yield 'a list as a stream' => [static fn(self $t) => $t->filtersAListThatComesAsAStream()];
        yield 'tools' => [static fn(self $t) => $t->listsWhatThePolicyAllows('tools/list', 'tools', 'name', ['admin', 'plain', 'public', 'roled'])];
        yield 'resources' => [static fn(self $t) => $t->listsWhatThePolicyAllows('resources/list', 'resources', 'uri', ['doc://admin', 'doc://plain', 'doc://public', 'doc://roled'])];
        yield 'templates' => [static fn(self $t) => $t->listsTheTemplates()];
    }

    public function testAListWithoutAPolicyAnswerFails(): void
    {
        // It allows the list itself and then answers nothing about its entries.
        $engine = new class implements ZitadelCoazEvaluatorInterface {
            public function evaluate(array $questions): array
            {
                if (($questions[0] ?? null)?->resource->type !== 'mcp_server') {
                    throw new ZitadelServerUnavailableException('down');
                }

                return [new ZitadelAnswer(true)];
            }
        };
        $response = $this->ask($this->server($this->catalog()), $this->guard($engine), $this->bearer(), 'tools/list');

        self::assertStringNotContainsString('"tools"', (string) $response->getBody());
        self::assertStringContainsString('permission_missing', (string) $response->getBody());
    }

    public function testADenialDoesNotHideTheEntriesAfterIt(): void
    {
        // It answers as a decision point that stops at the first no.
        $engine = new class implements ZitadelCoazEvaluatorInterface {
            public function evaluate(array $questions): array
            {
                $allowed = true;

                return array_map(static function (ZitadelEvaluation $q) use (&$allowed): ZitadelAnswer {
                    $allowed = $allowed && !in_array($q->resource->id, ['admin', 'plain'], true);

                    return new ZitadelAnswer($allowed);
                }, $questions);
            }
        };
        $response = $this->ask($this->server($this->catalog()), $this->guard($engine), $this->bearer(), 'tools/list');

        // The first entry, `plain`, is refused. The entries after it are still shown.
        self::assertSame(['mapped', 'open', 'public'], self::listed($response));
    }

    #[DataProvider('aFilteredListIsOnePageWithoutACursorCases')]
    public function testAFilteredListIsOnePageWithoutACursor(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function aFilteredListIsOnePageWithoutACursorCases(): iterable
    {
        yield 'the pages of the server' => [static fn(self $t) => $t->answersOnePage()];
        yield 'a streamed list' => [static fn(self $t) => $t->readsAStreamedListToItsEnd()];
    }

    private function readsAStreamedListToItsEnd(): void
    {
        $handler = new class implements RequestHandlerInterface {
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                $last = str_contains((string) $request->getBody(), 'cursor');
                $result = ['tools' => [['name' => $last ? 'c_open' : 'a_open']]] + ($last ? [] : ['nextCursor' => 'n']);

                return new Response(
                    200,
                    ['Content-Type' => 'text/event-stream'],
                    'data: ' . json_encode(['jsonrpc' => '2.0', 'id' => 1, 'result' => $result], JSON_THROW_ON_ERROR) . "\n\n",
                );
            }
        };
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $this->paged(), new ZitadelResourceUrl(self::URL));
        $response = $endpoint->process($this->message('{"jsonrpc":"2.0","id":1,"method":"tools/list"}'), $handler);

        self::assertSame(['a_open', 'c_open'], self::listed($response));
        self::assertStringNotContainsString('nextCursor', (string) $response->getBody());
        // A cursor of the client would start the list in the middle of what is filtered.
        $response = $endpoint->process($this->message('{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"cursor":"n"}}'), $handler);
        self::assertSame(['a_open', 'c_open'], self::listed($response));
    }

    public function testTheFirstRequestsAreFilteredToo(): void
    {
        // PHP serves one request at a time, so each of these is the first of its own endpoint.
        for ($i = 0; $i < 20; ++$i) {
            $this->setUp();
            $registry = $this->paged();
            $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));

            self::assertSame(['a_open', 'c_open'], self::listed($this->ask($this->server($registry, 1), $endpoint, null, 'tools/list')));
        }
    }

    #[DataProvider('atMost100PagesAreReadCases')]
    public function testAtMost100PagesAreRead(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function atMost100PagesAreReadCases(): iterable
    {
        // Four entries are on the first pages. 96 more make 100 pages, which is the most.
        yield '100 pages are served' => [static fn(self $t) => $t->readsThePages(96, true)];
        yield '101 pages are refused' => [static fn(self $t) => $t->readsThePages(97, false)];
    }

    #[DataProvider('sharedVisibilityVectorsCases')]
    public function testSharedVisibilityVectors(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function sharedVisibilityVectorsCases(): iterable
    {
        foreach (self::visibility() as $name => $row) {
            yield 'developer choice: ' . self::named($name, $row) => [static fn(self $t) => $t->showsWhatTheDeveloperChooses(...$row)];
        }
        foreach (Vectors::cases('mcp_gate', 'visibility.lists') as $at => [$case]) {
            yield 'list ' . json_encode($case['caller']) . ' ' . $at => [static fn(self $t) => $t->listsAsTheVector($case)];
        }
        foreach (Vectors::cases('mcp_gate', 'visibility.calls') as $at => [$case]) {
            yield 'call ' . $at => [static fn(self $t) => $t->callsAsTheVector($case)];
        }
    }

    #[DataProvider('sharedPolicyVisibilityVectorsCases')]
    public function testSharedPolicyVisibilityVectors(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function sharedPolicyVisibilityVectorsCases(): iterable
    {
        foreach (Vectors::cases('mcp_gate', 'policy.anonymousLists') as $at => [$case]) {
            yield 'list ' . $at => [static fn(self $t) => $t->listsUnderThePolicy($case)];
        }
        foreach (Vectors::cases('mcp_gate', 'policy.anonymousCalls') as $at => [$case]) {
            yield 'call ' . $at => [static fn(self $t) => $t->callsUnderThePolicy($case)];
        }
    }

    #[DataProvider('sharedMalformedVisibilityIsRefusedCases')]
    public function testSharedMalformedVisibilityIsRefused(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function sharedMalformedVisibilityIsRefusedCases(): iterable
    {
        foreach (Vectors::cases('mcp_gate', 'visibility.malformed') as $at => [$rule]) {
            yield json_encode($rule) . ' ' . $at => [static fn(self $t) => $t->refusesTheMalformedRule($rule)];
        }
    }

    /** Tools of which two are public, listed in this order. */
    private function paged(int $more = 0): Registry
    {
        $registry = new Registry();
        foreach ([
            'a_open' => ['public' => true],
            'b_payroll' => ['roles' => ['admin']],
            'c_open' => ['public' => true],
            'd_hidden' => ['scopes' => ['todos:read']],
        ] as $name => $rule) {
            $registry->registerTool($this->tool($name, $rule), static fn(): string => '');
        }
        for ($i = 0; $i < $more; ++$i) {
            $registry->registerTool($this->tool(sprintf('e%03d', $i), ['public' => true]), static fn(): string => '');
        }

        return $registry;
    }

    /**
     * @param list<string> $anonymous
     * @param list<string> $known
     */
    private function showsWhatTheDeveloperChooses(bool $everyone, array $anonymous, array $known): void
    {
        $rules = [
            'plain' => null,
            'wipe' => ['roles' => ['admin']],
            'shown' => ['roles' => ['admin'], 'visibleToEveryone' => true],
            'hidden' => ['roles' => ['admin'], 'visibleToEveryone' => false],
            'broken' => ['visibleToEveryone' => 'yes'],
        ];
        $registry = new Registry();
        foreach ($rules as $name => $rule) {
            $registry->registerTool(
                new Tool($name, null, ['type' => 'object', 'properties' => [], 'required' => []], null, null, meta: $rule === null ? null : [ZitadelPolicy::KEY => $rule]),
                static fn(): string => '',
            );
        }
        // The broken rule would also break the discovery document, which a challenge names.
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL), visibleToEveryone: $everyone);
        $answer = new Response(200, ['Content-Type' => 'application/json'], '{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"plain"},{"name":"wipe"},{"name":"shown"},{"name":"hidden"},{"name":"broken"}]}}');

        foreach ([[null, $anonymous], [$this->bearer(), $known]] as [$token, $visible]) {
            $body = Json::object((string) $this->send($endpoint, $token, 'tools/list', [], $answer)->getBody());
            self::assertSame($visible, array_column((array) ((Json::map($body['result'] ?? null) ?? [])['tools'] ?? []), 'name'));
        }
        self::assertSame(401, $this->send($endpoint, null, 'tools/call', ['name' => 'shown'])->getStatusCode());
        self::assertSame(403, $this->send($endpoint, $this->bearer(), 'tools/call', ['name' => 'shown'])->getStatusCode());
    }

    /** @return iterable<string, array{bool, list<string>, list<string>}> */
    public static function visibility(): iterable
    {
        yield 'only what the caller may call' => [false, ['plain', 'shown'], ['plain', 'shown']];
        yield 'everything' => [true, ['plain', 'wipe', 'shown'], ['plain', 'wipe', 'shown']];
    }

    /**
     * @param list<string> $visible
     * @param array<string, mixed>|null $claims null for a caller without a token
     */
    private function listsOnlyWhatTheCallerMayCall(string $method, string $key, string $field, ?array $claims, bool $decides, array $visible): void
    {
        $entries = array_map(
            static fn(string $name): array => [$field => match ($key) {
                'resources' => 'doc://' . $name,
                default => $name,
            }, 'inputSchema' => new \stdClass()],
            ['plain', 'mapped', 'open', 'public', 'admin', 'roled'],
        );
        if ($key === 'resourceTemplates') {
            $entries = [[$field => 'db://{id}'], [$field => 'db://secret/{id}']];
        }
        $answer = new Response(200, ['Content-Type' => 'application/json', 'Content-Length' => '9999'], json_encode(
            ['jsonrpc' => '2.0', 'id' => 1, 'result' => [$key => $entries, 'cacheScope' => 'public']],
            JSON_THROW_ON_ERROR,
        ));
        $endpoint = $this->guard($decides ? $this->decider() : null, listing: true);
        $response = $this->send($endpoint, $claims === null ? null : $this->bearer($claims), $method, [], $answer);
        $body = Json::map(Json::object((string) $response->getBody())['result'] ?? null) ?? [];

        self::assertSame($visible, array_column((array) ($body[$key] ?? []), $field));
        self::assertArrayNotHasKey('nextCursor', $body);
        self::assertSame('private', $body['cacheScope']);
        self::assertFalse($response->hasHeader('Content-Length'));
        self::assertStringContainsString('"inputSchema":{}', $key === 'resourceTemplates' ? '"inputSchema":{}' : (string) $response->getBody());
    }

    /** @return iterable<string, array{string, string, string, array<string, mixed>|null, bool, list<string>}> */
    public static function listings(): iterable
    {
        $user = ['client_id' => 'app', 'sid' => 's'];
        $role = [...$user, 'urn:zitadel:iam:user:resourceowner:id' => 'o', 'urn:zitadel:iam:org:project:roles' => ['admin' => ['o' => 'o']]];
        // A scope can be asked for at the call, so the entry stays in the list.
        yield 'tools' => ['tools/list', 'tools', 'name', $user, true, ['plain', 'public', 'admin']];
        yield 'tools with the role' => ['tools/list', 'tools', 'name', $role, true, ['plain', 'public', 'admin', 'roled']];
        yield 'tools with the role and no team' => ['tools/list', 'tools', 'name', array_diff_key($role, ['urn:zitadel:iam:user:resourceowner:id' => 0]), true, ['plain', 'public', 'admin']];
        yield 'tools without a decider' => ['tools/list', 'tools', 'name', $user, false, ['plain', 'public', 'admin']];
        // An entry without a rule and without a mapping is shown before the login.
        yield 'tools without a token' => ['tools/list', 'tools', 'name', null, true, ['plain', 'public']];
        yield 'tools without a token and without a decider' => ['tools/list', 'tools', 'name', null, false, ['plain', 'public']];
        yield 'resources without a token' => ['resources/list', 'resources', 'uri', null, true, ['doc://plain', 'doc://public']];
        yield 'prompts' => ['prompts/list', 'prompts', 'name', $user, true, ['plain', 'public', 'admin']];
        yield 'resources' => ['resources/list', 'resources', 'uri', $user, true, ['doc://plain', 'doc://public', 'doc://admin']];
        yield 'templates' => ['resources/templates/list', 'resourceTemplates', 'uriTemplate', $user, false, ['db://{id}']];
    }

    private function showsMarkedEntriesBeforeTheLoginWithADecisionPoint(): void
    {
        $registry = $this->catalog();
        $secret = [ZitadelPolicy::COAZ_KEY => (new ZitadelPolicy(coaz: [new ZitadelCoazEvaluation('secret', new ZitadelCoazResource('doc', 'x'))]))->meta()[ZitadelPolicy::COAZ_KEY]];
        $registry->registerTool(
            new Tool('marked', null, ['type' => 'object', 'properties' => [], 'required' => []], null, null, meta: [...$secret, ZitadelPolicy::KEY => ['visibleToEveryone' => true]]),
            static fn(): string => '',
        );
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL), decider: $this->decider());
        $answer = new Response(200, ['Content-Type' => 'application/json'], '{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"mapped"},{"name":"marked"}]}}');

        $response = $this->send($endpoint, null, 'tools/list', [], $answer);

        self::assertSame(200, $response->getStatusCode());
        self::assertStringNotContainsString('mapped', (string) $response->getBody());
        self::assertStringContainsString('marked', (string) $response->getBody());
        self::assertSame(401, $this->send($endpoint, null, 'tools/call', ['name' => 'marked'])->getStatusCode());
        self::assertSame([], $this->asked);
    }

    private function neverListsAMappedEntryThatNothingCanDecide(): void
    {
        $answer = new Response(200, ['Content-Type' => 'application/json'], '{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"plain"},{"name":"mapped"},{"name":"open"}]}}');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $this->catalog(), new ZitadelResourceUrl(self::URL), visibleToEveryone: true);

        foreach ([null, $this->bearer()] as $token) {
            $body = (string) $this->send($endpoint, $token, 'tools/list', [], $answer)->getBody();

            self::assertStringContainsString('"plain"', $body);
            self::assertStringNotContainsString('mapped', $body);
            self::assertStringNotContainsString('"open"', $body);
        }
    }

    private function filtersAListThatComesAsAStream(): void
    {
        $data = '{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"plain"},{"name":"roled"}]}}';
        $answer = new Response(200, ['Content-Type' => 'text/event-stream'], "event: message\ndata: " . $data . "\n\n");
        $response = $this->send($this->guard(), $this->bearer(), 'tools/list', [], $answer);

        self::assertStringContainsString('plain', (string) $response->getBody());
        self::assertStringNotContainsString('roled', (string) $response->getBody());
    }

    /** @param list<string> $want */
    private function listsWhatThePolicyAllows(string $method, string $member, string $key, array $want): void
    {
        $token = $this->bearer(['urn:zitadel:iam:user:resourceowner:id' => 'o', 'urn:zitadel:iam:org:project:roles' => ['admin' => ['o' => 'o']]]);
        $response = $this->ask($this->server($this->catalog()), $this->guard($this->decider()), $token, $method);

        self::assertSame($want, self::listed($response, $member, $key));
    }

    private function listsTheTemplates(): void
    {
        $token = $this->bearer(['urn:zitadel:iam:user:resourceowner:id' => 'o', 'urn:zitadel:iam:org:project:roles' => ['admin' => ['o' => 'o']]]);
        $response = $this->ask($this->server($this->catalog()), $this->guard($this->decider()), $token, 'resources/templates/list');

        self::assertContains('db://{id}', self::listed($response, 'resourceTemplates', 'uriTemplate'));
    }

    private function answersOnePage(): void
    {
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $this->paged(), new ZitadelResourceUrl(self::URL));
        $response = $this->ask($this->server($this->paged(), 1), $endpoint, null, 'tools/list');

        self::assertSame(['a_open', 'c_open'], self::listed($response));
        self::assertStringNotContainsString('nextCursor', (string) $response->getBody());
    }

    private function readsThePages(int $count, bool $served): void
    {
        $registry = $this->paged($count);
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        $server = $this->server($registry, 1);
        $list = (string) $this->ask($server, $endpoint, null, 'tools/list')->getBody();

        self::assertSame($served, str_contains($list, '"name":"a_open"'), $list);
        self::assertSame(!$served, str_contains($list, 'permission_missing'));
        // The rules of a call come from the registry, so no page limit applies to them.
        self::assertSame(200, $this->ask($server, $endpoint, null, 'tools/call', ['name' => 'a_open'])->getStatusCode());
    }

    private function visibilityRegistry(): Registry
    {
        $visibility = self::map(Vectors::file('mcp_gate')['visibility'] ?? null);
        $entries = self::map($visibility['entries'] ?? null);
        $registry = new Registry();
        foreach ($entries as $name => $rule) {
            $registry->registerTool(
                new Tool($name, null, ['type' => 'object', 'properties' => [], 'required' => []], null, null, meta: $rule === null ? null : [ZitadelPolicy::KEY => $rule]),
                static fn(): string => '',
            );
        }

        return $registry;
    }

    /** @param array<array-key, mixed> $case */
    private function listsAsTheVector(array $case): void
    {
        $entries = self::map(self::map(Vectors::file('mcp_gate')['visibility'] ?? null)['entries'] ?? null);
        $listed = new Response(200, ['Content-Type' => 'application/json'], json_encode(
            ['jsonrpc' => '2.0', 'id' => 1, 'result' => ['tools' => array_map(static fn(string $name): array => ['name' => $name], array_keys($entries))]],
            JSON_THROW_ON_ERROR,
        ));
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $this->visibilityRegistry(), new ZitadelResourceUrl(self::URL), visibleToEveryone: $case['visibleToEveryone'] === true);
        $body = Json::object((string) $this->send($endpoint, $this->tokenOf($case['caller']), 'tools/list', [], $listed)->getBody());
        $names = array_column((array) (self::map($body['result'] ?? null)['tools'] ?? []), 'name');
        sort($names);

        self::assertSame($case['names'], $names);
    }

    /** @param array<array-key, mixed> $case */
    private function callsAsTheVector(array $case): void
    {
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $this->visibilityRegistry(), new ZitadelResourceUrl(self::URL));
        $response = $this->send($endpoint, $this->tokenOf($case['caller']), 'tools/call', ['name' => $case['tool']]);

        self::assertSame($case['status'], $response->getStatusCode());
    }

    private function policyRegistry(): Registry
    {
        $policy = self::map(Vectors::file('mcp_gate')['policy'] ?? null);
        $entries = self::map($policy['entries'] ?? null);
        $mapping = (new ZitadelPolicy(coaz: [new ZitadelCoazEvaluation('secret', new ZitadelCoazResource('doc', 'x'))]))->meta()[ZitadelPolicy::COAZ_KEY];
        $registry = new Registry();
        foreach ($entries as $name => $entry) {
            $entry = self::map($entry);
            $meta = [
                ...(isset($entry['rule']) ? [ZitadelPolicy::KEY => $entry['rule']] : []),
                ...(($entry['mapped'] ?? false) === true ? [ZitadelPolicy::COAZ_KEY => $mapping] : []),
            ];
            $registry->registerTool(
                new Tool($name, null, ['type' => 'object', 'properties' => [], 'required' => []], null, null, meta: $meta === [] ? null : $meta),
                static fn(): string => '',
            );
        }

        return $registry;
    }

    /** @param array<array-key, mixed> $case */
    private function listsUnderThePolicy(array $case): void
    {
        $entries = self::map(self::map(Vectors::file('mcp_gate')['policy'] ?? null)['entries'] ?? null);
        $listed = new Response(200, ['Content-Type' => 'application/json'], json_encode(
            ['jsonrpc' => '2.0', 'id' => 1, 'result' => ['tools' => array_map(static fn(string $name): array => ['name' => $name], array_keys($entries))]],
            JSON_THROW_ON_ERROR,
        ));
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $this->policyRegistry(), new ZitadelResourceUrl(self::URL), decider: $this->decider(), visibleToEveryone: $case['visibleToEveryone'] === true);
        $body = Json::object((string) $this->send($endpoint, null, 'tools/list', [], $listed)->getBody());
        $names = array_column((array) (self::map($body['result'] ?? null)['tools'] ?? []), 'name');
        sort($names);

        self::assertSame($case['names'], $names);
    }

    /** @param array<array-key, mixed> $case */
    private function callsUnderThePolicy(array $case): void
    {
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $this->policyRegistry(), new ZitadelResourceUrl(self::URL), decider: $this->decider());
        $response = $this->send($endpoint, null, 'tools/call', ['name' => $case['name']]);

        self::assertSame($case['status'], $response->getStatusCode());
    }

    private function refusesTheMalformedRule(mixed $rule): void
    {
        $this->throws(ZitadelConfigInvalidException::class, static fn() => ZitadelPolicy::fromMeta($rule));
        $registry = new Registry();
        $registry->registerTool($this->tool('malformed', $rule), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));

        self::assertSame(500, $this->send($endpoint, $this->bearer(), 'tools/call', ['name' => 'malformed'])->getStatusCode());
    }
}
