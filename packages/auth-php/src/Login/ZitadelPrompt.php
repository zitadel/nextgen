<?php

declare(strict_types=1);

namespace Zitadel\Auth\Login;

/**
 * The `prompt` of OpenID Connect.
 */
enum ZitadelPrompt: string
{
    case None = 'none';
    case Login = 'login';
    case Consent = 'consent';
    case SelectAccount = 'select_account';
    case Create = 'create';
}
