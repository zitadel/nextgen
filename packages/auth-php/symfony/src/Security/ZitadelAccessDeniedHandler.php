<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Security;

use Symfony\Bundle\SecurityBundle\Security;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Symfony\Component\Security\Core\Exception\AccessDeniedException;
use Symfony\Component\Security\Http\Authorization\AccessDeniedHandlerInterface;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;
use Zitadel\Auth\ZitadelAuth;

/**
 * Answers a denied `zitadel.` permission as the library does: 403 with `insufficient_scope`, or
 * 401 with `insufficient_user_authentication` for a step up (RFC 9470). Without it, Symfony
 * answers 403. Set it as `access_denied_handler` of the firewall.
 */
final readonly class ZitadelAccessDeniedHandler implements AccessDeniedHandlerInterface
{
    public function __construct(
        private ZitadelPermissions $permissions,
        private Security $security,
        private ZitadelRequestAdapter $adapter,
        private ZitadelAuth $auth,
    ) {}

    #[\Override]
    public function handle(Request $request, AccessDeniedException $accessDeniedException): ?Response
    {
        $principal = ZitadelToken::principal($this->security->getToken());
        foreach ($accessDeniedException->getAttributes() as $attribute) {
            if ($principal === null || !is_string($attribute) || !str_starts_with($attribute, ZitadelPermissions::PREFIX)) {
                continue;
            }
            $refusal = $this->permissions->refusal($principal, $attribute, $accessDeniedException->getSubject());
            if ($refusal !== null) {
                $http = $this->auth->services->http;

                return $this->adapter->toSymfony($refusal->toResponse($http->responseFactory, $http->streamFactory));
            }
        }

        return null;
    }
}
