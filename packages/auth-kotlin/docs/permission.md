# Permission

```kotlin
val admin = auth.can(principal, ZitadelRole.of("admin"))
val answer = auth.decide(principal, ZitadelAction.of("read"))
```

`auth.can` answers `true` or `false`, and `auth.decide` returns the whole `ZitadelAnswer`, with its `allowed` flag and the `reason` of a refusal. Roles and scopes are read from the token of the caller.

`auth.canAll(principal, subject, objects)` is `true` only when the answer is `true` for every object, and an empty list allows. `auth.decideAll(principal, subject, objects)` returns the answer of each object, in the order of the objects. An object is a `ZitadelObjectRef` of a type and an ID, and only an action can name an object.

Actions need a decider. Give your own `ZitadelDecider` in the `decider` option, and `auth.canAnswer(action)` tells whether a decider of the application answers the kind of an action. A decider is an interface with a `decide` function that answers a list of questions, and it answers the kinds in `answers()`, which is only `action` by default:

```kotlin
val decider =
    object : ZitadelDecider {
        override fun decide(questions: List<ZitadelQuestion>): List<ZitadelAnswer> =
            questions.map { question ->
                if (question.subject == ZitadelAction.of("read")) {
                    ZitadelAnswer.allow()
                } else {
                    ZitadelAnswer.deny("only read is allowed")
                }
            }
    }
val auth =
    ZitadelAuth(
        ZitadelAuthConfig.fromEnv(System.getenv()),
        ZitadelAuthOptions.builder().decider(decider).build(),
    )
```

Asking an action that no decider answers is not a refusal. It raises `config_invalid` for the field `decider`, and so does an object that a role or scope question names. The library's own roles and scopes have their deciders already. Check yours with `ZitadelDeciderContract.verify(decider, questions)`.
