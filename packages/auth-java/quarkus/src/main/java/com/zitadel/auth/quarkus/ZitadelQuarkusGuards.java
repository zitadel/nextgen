package com.zitadel.auth.quarkus;

import com.zitadel.auth.jaxrs.ZitadelGuardFeature;
import jakarta.enterprise.inject.Instance;
import jakarta.inject.Inject;
import jakarta.ws.rs.container.ContainerRequestFilter;
import jakarta.ws.rs.container.DynamicFeature;
import jakarta.ws.rs.container.ResourceInfo;
import jakarta.ws.rs.core.Configuration;
import jakarta.ws.rs.core.FeatureContext;
import jakarta.ws.rs.ext.Provider;
import java.util.Map;

/** Applies every {@link ZitadelGuardFeature} bean of the application, with guards that never run on the event loop. */
@Provider
public class ZitadelQuarkusGuards implements DynamicFeature {
    @Inject
    Instance<ZitadelGuardFeature> features;

    @Override
    public void configure(ResourceInfo resource, FeatureContext context) {
        features.forEach(feature -> feature.configure(resource, new Offloading(context)));
    }

    // The feature registers nothing but instances of its filters, with a priority.
    private record Offloading(FeatureContext context) implements FeatureContext {
        @Override
        public FeatureContext register(Object filter, int priority) {
            context.register(new Offload((ContainerRequestFilter) filter), priority);
            return this;
        }

        @Override
        public Configuration getConfiguration() {
            return context.getConfiguration();
        }

        @Override
        public FeatureContext property(String name, Object value) {
            context.property(name, value);
            return this;
        }

        @Override
        public FeatureContext register(Class<?> type) {
            throw new UnsupportedOperationException();
        }

        @Override
        public FeatureContext register(Class<?> type, int priority) {
            throw new UnsupportedOperationException();
        }

        @Override
        public FeatureContext register(Class<?> type, Class<?>... contracts) {
            throw new UnsupportedOperationException();
        }

        @Override
        public FeatureContext register(Class<?> type, Map<Class<?>, Integer> contracts) {
            throw new UnsupportedOperationException();
        }

        @Override
        public FeatureContext register(Object filter) {
            throw new UnsupportedOperationException();
        }

        @Override
        public FeatureContext register(Object filter, Class<?>... contracts) {
            throw new UnsupportedOperationException();
        }

        @Override
        public FeatureContext register(Object filter, Map<Class<?>, Integer> contracts) {
            throw new UnsupportedOperationException();
        }
    }
}
