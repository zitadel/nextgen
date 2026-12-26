<?php

declare(strict_types=1);

namespace Zitadel\Auth\Spec;

use Nyholm\Psr7\Response;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;

/**
 * The session API of ZITADEL, which the mock server does not have.
 */
final class SpecSessionApi implements RequestHandlerInterface
{
    public bool $live = true;

    /** @var list<ServerRequestInterface> */
    public array $requests = [];

    public function __construct(private readonly string $projectId = 'project-1') {}

    #[\Override]
    public function handle(ServerRequestInterface $request): ResponseInterface
    {
        $this->requests[] = $request;
        if (!$this->live || $request->getHeaderLine('Cookie') !== '__Host-zitadel_session=hosted-token') {
            return new Response(401);
        }
        if (str_ends_with($request->getUri()->getPath(), '/csrf')) {
            return new Response(200, [], '{"csrf_token":"csrf-1"}');
        }
        if ($request->getMethod() === 'DELETE') {
            $this->live = $request->getHeaderLine('X-Zitadel-CSRF') !== 'csrf-1';

            return new Response($this->live ? 403 : 204);
        }

        return new Response(200, [], (string) json_encode([
            'session_id' => 'session-1', 'user_id' => 'ada', 'project_id' => $this->projectId,
        ]));
    }
}
