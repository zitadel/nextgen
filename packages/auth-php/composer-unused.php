<?php

declare(strict_types=1);

use ComposerUnused\ComposerUnused\Configuration\Configuration;

// Every package in `require` is used, so there are no exceptions.
return static fn(Configuration $config): Configuration => $config;
