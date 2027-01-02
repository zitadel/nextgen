<?php

declare(strict_types=1);

namespace Zitadel\Auth\Guard;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelChallenge;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Internal\BrowserPage;
use Zitadel\Auth\Internal\CrossSite;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Permission\ZitadelObjectRef;
use Zitadel\Auth\Permission\ZitadelQuestion;
use Zitadel\Auth\Permission\ZitadelRoleDecider;
use Zitadel\Auth\Permission\ZitadelScopeDecider;
use Zitadel\Auth\Session\ZitadelSessions;

/**
 * Needs a role, a scope or an action. It runs after a guard that set the principal.
 */
final readonly class ZitadelPermissionGuard implements ZitadelGuardInterface
{
    public function __construct(
        private ZitadelDeciderInterface $decider,
        private ZitadelRole|ZitadelScope|ZitadelAction $subject,
        private ?ZitadelTeamId $team = null,
        private ?ZitadelObjectRef $object = null,
        private ?ZitadelSessions $sessions = null,
    ) {
        if (
            ($decider instanceof ZitadelRoleDecider && !$subject instanceof ZitadelRole)
            || ($decider instanceof ZitadelScopeDecider && !$subject instanceof ZitadelScope)
        ) {
            throw new ZitadelConfigInvalidException('decider', 'cannot answer this kind of question');
        }
        if ($object !== null && !$subject instanceof ZitadelAction) {
            throw new ZitadelConfigInvalidException('object', 'is used by an action only');
        }
        if ($team !== null && $decider instanceof ZitadelScopeDecider) {
            throw new ZitadelConfigInvalidException('team', 'is not used by a scope check');
        }
    }

    #[\Override]
    public function decide(ServerRequestInterface $request): ZitadelProceed|ZitadelRefuse
    {
        $principal = $request->getAttribute(ZitadelPrincipal::class);
        if (!$principal instanceof ZitadelPrincipal) {
            return BrowserPage::unauthenticated($request);
        }
        $refused = CrossSite::ofSession($request, $this->sessions?->host($request));
        if ($refused !== null) {
            return $refused;
        }
        try {
            $answers = $this->decider->decide([new ZitadelQuestion($principal, $this->subject, $this->object, $this->team)]);
        } catch (ZitadelTemporaryException $e) {
            return new ZitadelRefuse(503, $e->errorCode, headers: ['Retry-After' => '5'], previous: $e);
        } catch (\Throwable $e) {
            // A decider that fails never allows anything.
            return new ZitadelRefuse(403, ZitadelErrorCode::PermissionMissing, previous: $e);
        }
        if (count($answers) !== 1 || !$answers[0]->allowed) {
            $challenge = $this->subject instanceof ZitadelScope
                ? new ZitadelChallenge('Bearer', ['error' => 'insufficient_scope', 'scope' => $this->subject->value])
                : null;

            return new ZitadelRefuse(403, ZitadelErrorCode::PermissionMissing, $challenge);
        }

        return new ZitadelProceed();
    }
}
