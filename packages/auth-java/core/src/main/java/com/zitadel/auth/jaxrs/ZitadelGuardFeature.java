package com.zitadel.auth.jaxrs;

import com.zitadel.auth.guard.ZitadelAllGuards;
import com.zitadel.auth.guard.ZitadelGuard;
import com.zitadel.auth.webhook.ZitadelWebhookVerifier;
import jakarta.ws.rs.Priorities;
import jakarta.ws.rs.container.DynamicFeature;
import jakarta.ws.rs.container.ResourceInfo;
import jakarta.ws.rs.core.FeatureContext;
import java.lang.annotation.Annotation;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.List;

/**
 * Protects the resource methods that carry an annotation of yours, on the method or on its class. A method with
 * several of them needs every guard, in the order in which they were added here.
 *
 * <p>Register an instance, or extend it with a {@code @Provider} class that adds the rules in its constructor.
 * The annotations need {@code @Retention(RUNTIME)}.
 */
public class ZitadelGuardFeature implements DynamicFeature {
    private record Guarded(Class<? extends Annotation> annotation, ZitadelGuard guard) {
    }

    private record Hooked(Class<? extends Annotation> annotation, ZitadelWebhookVerifier verifier) {
    }

    // A container takes one provider of a class, so these differ from the filters an application registers.
    private static final class Annotated extends ZitadelGuardFilter {
        private Annotated(ZitadelGuard guard) {
            super(guard);
        }
    }

    private static final class AnnotatedWebhook extends ZitadelWebhookFilter {
        private AnnotatedWebhook(ZitadelWebhookVerifier verifier) {
            super(verifier);
        }
    }

    private final List<Guarded> guarded = new ArrayList<>();
    private final List<Hooked> hooked = new ArrayList<>();

    public ZitadelGuardFeature guard(Class<? extends Annotation> annotation, ZitadelGuard guard) {
        guarded.add(new Guarded(annotation, guard));
        return this;
    }

    public ZitadelGuardFeature webhook(Class<? extends Annotation> annotation, ZitadelWebhookVerifier verifier) {
        hooked.add(new Hooked(annotation, verifier));
        return this;
    }

    private static boolean marked(ResourceInfo resource, Class<? extends Annotation> annotation) {
        return resource.getResourceClass().isAnnotationPresent(annotation)
                || onMethodOrSupertype(resource.getResourceMethod(), annotation);
    }

    /** The annotation on the method, or on the same method of an interface or superclass that it implements. */
    private static boolean onMethodOrSupertype(Method method, Class<? extends Annotation> annotation) {
        if (method == null) {
            return false;
        }
        if (method.isAnnotationPresent(annotation)) {
            return true;
        }
        Class<?> owner = method.getDeclaringClass();
        List<Class<?>> supertypes = new ArrayList<>(List.of(owner.getInterfaces()));
        if (owner.getSuperclass() != null) {
            supertypes.add(owner.getSuperclass());
        }
        for (Class<?> supertype : supertypes) {
            try {
                if (onMethodOrSupertype(supertype.getDeclaredMethod(method.getName(), method.getParameterTypes()),
                        annotation)) {
                    return true;
                }
            } catch (NoSuchMethodException e) {
            }
        }
        return false;
    }

    @Override
    public void configure(ResourceInfo resource, FeatureContext context) {
        ZitadelGuard[] guards = guarded.stream().filter(rule -> marked(resource, rule.annotation()))
                .map(Guarded::guard).toArray(ZitadelGuard[]::new);
        if (guards.length > 0) {
            // Before the checks of the container that need the caller, such as for roles.
            context.register(new Annotated(guards.length == 1 ? guards[0] : new ZitadelAllGuards(guards)),
                    Priorities.AUTHENTICATION);
        }
        hooked.stream().filter(rule -> marked(resource, rule.annotation())).findFirst().ifPresent(
                rule -> context.register(new AnnotatedWebhook(rule.verifier()), Priorities.AUTHENTICATION));
    }
}
