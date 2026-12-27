<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Failure\ZitadelErrorCode;

/**
 * The public names and the shared values are those of `../auth-testdata/parity.json`.
 */
final class ParityTest extends TestCase
{
    private const array AREAS = ['' => 'auth', 'Laravel' => 'laravel', 'Symfony' => 'symfony'];

    public function testThePublicNamesAreThoseOfTheParityFile(): void
    {
        $names = [
            ...$this->names(__DIR__ . '/../src', ''),
            ...$this->names(__DIR__ . '/../laravel/src', 'Laravel'),
            ...$this->names(__DIR__ . '/../symfony/src', 'Symfony'),
        ];
        $found = [];
        foreach ($names as [$area, $name]) {
            $found[$area][] = $name;
        }
        ksort($found);
        foreach ($found as &$list) {
            sort($list);
        }

        self::assertSame($found, $this->section('php'), json_encode($found, JSON_THROW_ON_ERROR));
    }

    public function testTheErrorCodesAreTheSharedOnes(): void
    {
        $codes = array_column(ZitadelErrorCode::cases(), 'value');
        sort($codes);

        self::assertSame($this->section('shared')['errorCodes'], $codes);
    }

    public function testTheSettingsAreTheSharedOnes(): void
    {
        $settings = array_map(
            static fn(\ReflectionProperty $p): string => strtolower($p->name),
            new \ReflectionClass(ZitadelAuthConfig::class)->getProperties(\ReflectionProperty::IS_PUBLIC),
        );
        // `mfaAcrValues` is an option in PHP, and the PSR-18 client holds the time limit.
        $settings[] = 'mfaacrvalues';
        $settings[] = 'timeout';
        $shared = $this->section('shared')['settings'] ?? null;
        self::assertIsArray($shared);
        $listed = array_map(static fn(mixed $name): string => strtolower(is_string($name) ? $name : ''), $shared);
        sort($settings);
        sort($listed);

        self::assertSame($listed, $settings);
    }

    public function testEverySharedSpecExists(): void
    {
        $specs = [];
        foreach (new \RecursiveIteratorIterator(new \RecursiveDirectoryIterator(__DIR__ . '/../spec')) as $file) {
            if ($file instanceof \SplFileInfo && str_ends_with($file->getFilename(), 'Spec.php')) {
                $specs[] = strtolower(substr($file->getFilename(), 0, -8));
            }
        }
        $shared = $this->section('shared')['specs'] ?? null;
        self::assertIsArray($shared);
        $listed = array_map(
            static fn(mixed $name): string => str_replace('_', '', is_string($name) ? $name : ''),
            $shared,
        );

        self::assertSame([], array_values(array_diff($listed, $specs)));
    }

    /** @return array<string, mixed> */
    private function section(string $name): array
    {
        $file = file_get_contents(__DIR__ . '/../../auth-testdata/parity.json');
        self::assertIsString($file);
        $all = json_decode($file, true, flags: JSON_THROW_ON_ERROR);
        self::assertIsArray($all);
        $section = $all[$name] ?? [];
        self::assertIsArray($section);

        /** @var array<string, mixed> $section */
        return $section;
    }

    /** @return list<array{string, string}> area and name */
    private function names(string $root, string $area): array
    {
        $names = [];
        foreach (new \RecursiveIteratorIterator(new \RecursiveDirectoryIterator($root)) as $file) {
            if (!$file instanceof \SplFileInfo || $file->getExtension() !== 'php') {
                continue;
            }
            $folder = trim(substr($file->getPath(), strlen($root)), '/');
            $top = explode('/', $folder)[0];
            if ($top === 'Internal') {
                continue;
            }
            // A file of functions has no class, so it names no public type.
            if (preg_match('/^(final |abstract |readonly )*(class|interface|enum|trait) /m', (string) file_get_contents($file->getPathname())) !== 1) {
                continue;
            }
            $key = $area !== '' ? $area : $top;
            $names[] = [self::AREAS[$key] ?? strtolower($key), $file->getBasename('.php')];
        }

        return $names;
    }
}
