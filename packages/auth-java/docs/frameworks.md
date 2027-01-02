# Frameworks

Every adapter is in the `auth` artifact. The Servlet and Jakarta REST APIs are optional: your server brings them, and no other package may use them.

## Servlet

`com.zitadel.auth.servlet` has `ZitadelServletFilter`, which serves the login routes and the sessions, and `ZitadelGuardFilter`, which answers a guard. The hosted routes are matched below the context path of the application. A login or logout body over 1 MiB gets 413. Tomcat is tested by the end-to-end specs, which need Docker. Jetty and Spring Boot are not tested.

```java
Filter sessions = new ZitadelServletFilter(auth);                // map to /*
Filter signedIn = new ZitadelGuardFilter(auth.guards().login()); // map to the protected paths
```

## Jakarta REST

`com.zitadel.auth.jaxrs` has `ZitadelJaxRsFilter` and `ZitadelGuardFeature`. Jersey 3.1 is tested in this repository. Dropwizard 5.0 and Helidon MP 4.5 were tried once by hand. RESTEasy is not tested. `ZitadelGuardFeature` guards a method that inherits its annotation from an interface or a superclass, as well as one that carries it.

Quarkus finds no provider in this library and runs pre-matching filters on its event loop, where the library must not block, so it is not supported.
