<?php

declare(strict_types=1);

namespace App;

use Symfony\Bundle\FrameworkBundle\Kernel\MicroKernelTrait;
use Symfony\Component\HttpKernel\Kernel as BaseKernel;

final class Kernel extends BaseKernel
{
    use MicroKernelTrait;

    // The example writes nothing into its folder: caches and logs go to the temporary folder.
    #[\Override]
    public function getCacheDir(): string
    {
        return sys_get_temp_dir() . '/zitadel-example-symfony/cache/' . $this->environment;
    }

    #[\Override]
    public function getLogDir(): string
    {
        return sys_get_temp_dir() . '/zitadel-example-symfony/log';
    }
}
