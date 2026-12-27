<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Spec;

use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Zitadel\Auth\Failure\ZitadelWebhookInvalidException;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;
use Zitadel\Auth\Webhook\ZitadelWebhookVerifier;

/** A webhook endpoint of an application. */
final readonly class SpecWebhook
{
    public function __construct(
        private ZitadelWebhookVerifier $verifier,
        private ZitadelRequestAdapter $adapter,
    ) {}

    public function handle(Request $request): Response
    {
        try {
            return new Response($this->verifier->verify($this->adapter->toPsrWithBody($request)));
        } catch (ZitadelWebhookInvalidException) {
            return new Response('refused', 401);
        }
    }
}
