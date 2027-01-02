<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Internal\StrictJson;

final class StrictJsonTest extends TestCase
{
    #[DataProvider('messages')]
    public function testRefusesAMessageThatCanBeReadInTwoWays(string $json, bool $unambiguous): void
    {
        self::assertSame($unambiguous, StrictJson::isUnambiguous($json));
    }

    /** @return iterable<array{string, bool}> */
    public static function messages(): iterable
    {
        yield ['{"method":"a","params":{"name":"b","x":[{"name":1},{"name":2}]}}', true];
        yield ['{"a":"\"b\":","b":1}', true];
        yield ['{"params":{"arguments":{"Name":1}},"id":1}', true];
        yield ['{"method":"a","method":"b"}', false];
        yield ['{"method":"a","m\u0065thod":"b"}', false];
        yield ['{"params":{"name":"a","NAME":"b"}}', false];
        yield ['{"Method":"a"}', false];
        yield ['{"params":{"arguments":{"a":1,"a":2}}}', false];
        yield ['{"params":{"arguments":{"x":1}},"Name":1}', false];
        yield ['{"params":{"x":[1,{"URI":"a"}]}}', false];
        yield ['{"params":{"arguments":{"a":9007199254740992,"b":-1.5e30}},"id":9007199254740993}', true];
        yield ['{"params":{"arguments":{"a":[{"b":9007199254740993}]}}}', false];
        yield ['{"params":{"arguments":{"a":[1.0,1e30,0.0,0.30000000000000004]}}}', true];
        yield ['{"params":{"arguments":{"a":9007199254740993.0}}}', false];
        yield ['{"params":{"arguments":{"a":1.00000000000000001}}}', false];
        yield ['{"params":{"arguments":{"a":1e-400}}}', false];
        yield ['{"params":{"arguments":{"a":1.5e-9223372036854775808}}}', false];
        yield ['{"params":{"arguments":{"a\u017f":1}}}', false];
        yield ['{"params":{"arguments":{"\u212a":1}}}', false];
        yield ['{"method":1}', false];
        yield ['{"params":"a"}', false];
        yield ['{"params":{"name":1}}', false];
        yield ['{"params":{"arguments":[1]}}', false];
        yield ['{"method":"completion/complete","params":{"ref":{"uri":2}}}', false];
        yield ['{"params":{"name":"a\ufffd"}}', false];
        yield 'refuses the fraction that loses digits 1.0000000000000001' => ['{"params":{"arguments":{"n":1.0000000000000001}}}', false];
        yield 'refuses the fraction that loses digits 0.1000000000000000000001' => ['{"params":{"arguments":{"n":0.1000000000000000000001}}}', false];
        yield 'refuses the fraction that loses digits 1.5000000000000001e0' => ['{"params":{"arguments":{"n":1.5000000000000001e0}}}', false];
        yield 'refuses a number that loses digits outside the arguments' => ['{"params":{"_meta":{"id":9007199254740993}}}', false];
        yield 'refuses a task ID that is a number' => ['{"method":"tasks/get","params":{"taskId":1}}', false];
    }
}
