<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony;

use Symfony\Component\Config\Definition\Configurator\DefinitionConfigurator;
use Symfony\Component\DependencyInjection\ContainerBuilder;
use Symfony\Component\DependencyInjection\Loader\Configurator\ContainerConfigurator;
use Symfony\Component\HttpKernel\Bundle\AbstractBundle;
use Zitadel\Auth\Symfony\DependencyInjection\ZitadelServices;

/**
 * Connects the library to Symfony and its Security component, under the configuration key
 * `zitadel`. The settings are checked at first use, so `cache:clear` works without them.
 */
final class ZitadelBundle extends AbstractBundle
{
    #[\Override]
    public function configure(DefinitionConfigurator $definition): void
    {
        $node = $definition->rootNode()->children();
        // Checked at first use: web login and APIs need `issuer` and `client_id`, the hosted mode
        // needs `url`, `project_id` and `project_secret`.
        foreach (['issuer', 'client_id', 'url', 'project_id', 'project_secret', 'login_path', 'proxy_timeout'] as $name) {
            $node->scalarNode($name)->defaultNull()->end();
        }
        $signIn = $node->arrayNode('sign_in')->children();
        foreach (['account_name', 'flow_purpose', 'team_id'] as $name) {
            $signIn->scalarNode($name)->defaultNull()->end();
        }
        $node->booleanNode('trust_forwarded_headers')->defaultFalse()->end();
        foreach (['client_secret', 'redirect_url', 'secret', 'session_idle', 'session_max', 'leeway'] as $name) {
            $node->scalarNode($name)->defaultNull()->end();
        }
        $node->scalarNode('scopes')->defaultValue('')->end();
        $node->scalarNode('default_return_to')->defaultValue('/')->end();
        $node->scalarNode('callback_path')->defaultValue('/auth/callback')->cannotBeEmpty()->end();
        $node->scalarNode('cache')->defaultValue('cache.app')->cannotBeEmpty()->end();
        foreach (['http_client', 'lock', 'session_store', 'session_source', 'user_factory', 'options', 'decider'] as $name) {
            $node->scalarNode($name)->defaultNull()->end();
        }

        // Remembers signed messages so each is accepted once; all servers must share it.
        $node->scalarNode('replay_cache')->defaultNull()->end();

        $webhook = $node->arrayNode('webhook')->children();
        $webhook->scalarNode('signing_key')->defaultNull()->end();
        $webhook->scalarNode('decrypter')->defaultNull()->end();
        $webhook->integerNode('tolerance')->min(1)->defaultValue(300)->end();

        $mcp = $node->arrayNode('mcp')->addDefaultsIfNotSet()->children();
        $mcp->arrayNode('origins')->scalarPrototype()->cannotBeEmpty()->end()->end();
        $mcp->booleanNode('visible_to_everyone')->defaultFalse()->end();

        $authzen = $node->arrayNode('authzen')->children();
        $authzen->scalarNode('endpoint')->defaultNull()->end();
        $authzen->enumNode('id_encoding')->values(['none', 'openfga'])->defaultValue('none')->end();

        $assurance = $node->arrayNode('assurances')->useAttributeAsKey('name')->normalizeKeys(false)->arrayPrototype()->children();
        $assurance->booleanNode('mfa')->defaultFalse()->end();
        $assurance->integerNode('max_age')->min(1)->defaultNull()->end();
        $assurance->arrayNode('acr')->scalarPrototype()->end()->end();
        // A step up that asks for nothing would let every login pass.
        $assurance->end()->validate()
            // A value that is dropped would make the step up weaker.
            ->ifTrue(static fn(array $a): bool => !is_array($a['acr'])
                || !array_all($a['acr'], static fn(mixed $v): bool => is_string($v) && $v !== '')
                || (!$a['mfa'] && $a['max_age'] === null && $a['acr'] === []))
            ->thenInvalid('An assurance needs mfa, max_age or a list of acr values.');

        $resource = $node->arrayNode('resources')->useAttributeAsKey('name')->normalizeKeys(false)->arrayPrototype()->children();
        $resource->scalarNode('url')->isRequired()->end();
        foreach (['audiences', 'roles', 'scopes', 'proofs'] as $name) {
            $resource->arrayNode($name)->scalarPrototype()->end()->end();
        }
        $resource->arrayNode('callers')->requiresAtLeastOneElement()->defaultValue(['user'])
            ->enumPrototype()->values(['user', 'service'])->end()->end();
        $resource->booleanNode('remote')->defaultFalse()->end();
        $resource->booleanNode('problem_details')->defaultFalse()->end();
        $resource->scalarNode('token_type')->defaultValue('at+jwt')->end();
    }

    /** @param array<array-key, mixed> $config */
    #[\Override]
    public function loadExtension(array $config, ContainerConfigurator $container, ContainerBuilder $builder): void
    {
        ZitadelServices::register($config, $container, $builder);
    }
}
