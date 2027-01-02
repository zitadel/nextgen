<?php

declare(strict_types=1);

namespace App;

use Symfony\Component\HttpFoundation\Response;
use Symfony\Component\Routing\Attribute\Route;
use Symfony\Component\Security\Csrf\CsrfTokenManagerInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;

/** The bundle adds /auth/login, /auth/callback and /auth/logout. */
final readonly class PageController
{
    public function __construct(private CsrfTokenManagerInterface $tokens) {}

    #[Route('/', methods: ['GET'])]
    public function home(): Response
    {
        return new Response('<p><a href="/auth/login?return_to=/profile">Log in</a></p>');
    }

    // The access rules of security.yaml let only a user with a session in.
    #[Route('/profile', methods: ['GET'])]
    public function profile(ZitadelPrincipal $principal): Response
    {
        $id = htmlspecialchars($principal->id->value);
        $token = htmlspecialchars($this->tokens->getToken('logout')->getValue());

        // Logout changes state, so it is a form with a CSRF token and not a link.
        return new Response(<<<HTML
            <p>User {$id}</p>
            <form method="post" action="/auth/logout">
                <input type="hidden" name="_csrf_token" value="{$token}">
                <button>Log out</button>
            </form>
            HTML);
    }
}
