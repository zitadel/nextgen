<?php

declare(strict_types=1);

/*
 * One mock login server for the whole run. Its settings are those of the other libraries, plus
 * the issuers and switches that these specs need.
 */

use Zitadel\Auth\Spec\MockServer;
use Zitadel\Auth\Spec\SpecFixture;

MockServer::start();

uses()->afterEach(function (): void {
    SpecFixture::assertNoLeaks();
})->in(__DIR__);
