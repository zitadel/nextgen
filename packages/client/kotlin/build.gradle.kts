// SPDX-License-Identifier: MIT
plugins {
    kotlin("multiplatform") version "2.2.0"
    kotlin("plugin.serialization") version "2.2.0"
    id("org.jetbrains.kotlinx.kover") version "0.9.1"
    id("org.jlleitschuh.gradle.ktlint") version "12.1.2"
    id("io.gitlab.arturbosch.detekt") version "1.23.7"
    id("org.jetbrains.dokka") version "2.2.0"
    `maven-publish`
}

group = "com.zitadel"
version = "0.0.1"

publishing {
    publications {
        withType<MavenPublication> {
            pom {
                description.set(
                    "This is the next generation of the Zitadel identity platform.",
                )
                licenses {
                    license {
                        name.set("MIT")
                        url.set("https://spdx.org/licenses/MIT.html")
                    }
                }
            }
        }
    }
}

repositories {
    mavenCentral()
}

// A stable module name for the JPMS: without it the jar's file name decides the
// automatic module name, which changes with every version.
tasks.withType<Jar>().configureEach {
    if (name == "jvmJar") {
        manifest {
            attributes("Automatic-Module-Name" to "com.zitadel.client")
        }
    }
}

kotlin {
    // Use whatever JDK is on PATH (Docker container provides a recent JDK).
    // Toolchain auto-provisioning requires extra repos configured; we skip that.
    jvm()

    // The generated client uses `expect`/`actual` classes for the
    // platform-specific TraceContextUtil (common interface, jvm impl).
    // The Kotlin team still marks expect/actual *classes* (vs functions)
    // as Beta per KT-61573 and emits a warning at every compile site.
    // The opt-in flag silences it without changing semantics; the feature
    // ships in every stable Kotlin release we target and only the marker
    // is Beta.
    compilerOptions {
        // NOTE: kotlin warnings-as-errors (`allWarningsAsErrors.set(true)`) is
        // NOT armed yet — it is the one gate still deferred. The warning classes
        // that blocked it (the identity-sensitive `==` on a nullable java.time
        // field in `equals()`, the experimental contextual-serializer lookup and
        // the always-true type checks in the tests) are fixed; it is armed once a
        // run shows the compile output clean. The other compiled SDKs DO enforce
        // warnings-as-errors (java failOnWarning, csharp/swift, elixir, rust).
        freeCompilerArgs.add("-Xexpect-actual-classes")
        // The transport + serializer layers cast erased generic types
        // (e.g. `body as Map<String, Any?>` after an `is Map<*, *>` guard,
        // and the reified-`T` response deserialization) that the compiler
        // cannot prove safe at the call site. These casts are inherent to
        // OpenAPI's dynamic wire surface, so UNCHECKED_CAST is suppressed
        // globally rather than annotated at each generated call site.
        freeCompilerArgs.add("-Xwarning-level=UNCHECKED_CAST:disabled")
        // Generated tests deliberately exercise operations the OpenAPI spec
        // marks deprecated (the SDK propagates `@Deprecated` to consumers but
        // must still cover the deprecated path). No generated production code
        // consumes a deprecated symbol, so DEPRECATION is suppressed globally
        // rather than annotated on each generated test.
        freeCompilerArgs.add("-Xwarning-level=DEPRECATION:disabled")
        // The injectable clock (D232) is built on kotlin.time.Clock and kotlin.time.Instant,
        // which Kotlin 2.2 still marks experimental. The SDK opts in once for the module
        // instead of annotating every file that reads the time.
        optIn.add("kotlin.time.ExperimentalTime")
    }

    sourceSets {
        val commonMain by getting {
            kotlin.srcDirs("src/main/kotlin")
            dependencies {
                implementation("io.ktor:ktor-client-core:3.5.0")
                implementation("io.ktor:ktor-http:3.5.0")
                implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.11.0")
                implementation("org.jetbrains.kotlinx:kotlinx-coroutines-core:1.11.0")
                implementation("org.jetbrains.kotlinx:kotlinx-datetime:0.7.0")
            }
        }
        val jvmMain by getting {
            kotlin.srcDirs("src/jvmMain/kotlin")
            dependencies {
                implementation("io.ktor:ktor-client-cio:3.5.0")
                // Optional: the trace util reaches OpenTelemetry via GlobalOpenTelemetry
                // and catches LinkageError when it is absent, so compileOnly lets a
                // consumer omit it (matching the java SDK). The br/zstd codecs need no
                // compile dependency at all — they are reached purely by reflection
                // (DefaultApiClient.decodeViaInputStream) and advertised in
                // Accept-Encoding only when present — so they appear only in jvmTest.
                compileOnly("io.opentelemetry:opentelemetry-api:1.62.0")
                // Optional: only LoggingCallHook names SLF4J, so a client without it needs none.
                compileOnly("org.slf4j:slf4j-api:2.0.17")
            }
        }
        val jvmTest by getting {
            kotlin.srcDirs()
            dependencies {
                // Spelled as an explicit coordinate rather than kotlin("test-junit5")
                // so .openapi-generator/DEV-DEPENDENCIES can be checked against this
                // manifest by name.
                implementation("org.jetbrains.kotlin:kotlin-test-junit5:2.2.0")
                implementation("com.fasterxml.jackson.core:jackson-databind:2.22.0")
                implementation("io.opentelemetry:opentelemetry-sdk:1.62.0")
                implementation("io.opentelemetry:opentelemetry-sdk-testing:1.62.0")
                implementation("org.slf4j:slf4j-api:2.0.17")
                // Optional codecs are compileOnly in main; the compression tests
                // exercise the br/zstd decode paths, so provide them to the test runtime.
                implementation("org.brotli:dec:0.1.2")
                implementation("com.github.luben:zstd-jni:1.5.6-4")
            }
        }
    }
}

// Static analysis & formatting: detekt provides lint + static analysis,
// ktlint enforces Kotlin coding conventions. Detekt also pulls in the
// `detekt-formatting` and `detekt-rules-libraries` rulesets for extra
// coverage (formatting parity with ktlint + library-author rules).
detekt {
    buildUponDefaultConfig = true
    allRules = false
    autoCorrect = false
    source.setFrom(files("src/main/kotlin", "src/jvmMain/kotlin"))
    config.setFrom(files("detekt.yml"))
}

dependencies {
    detektPlugins("io.gitlab.arturbosch.detekt:detekt-formatting:1.23.7")
    detektPlugins("io.gitlab.arturbosch.detekt:detekt-rules-libraries:1.23.7")
}

tasks.withType<io.gitlab.arturbosch.detekt.Detekt>().configureEach {
    jvmTarget = "17"
    reports {
        html.required.set(true)
        xml.required.set(true)
        txt.required.set(false)
        sarif.required.set(false)
        md.required.set(false)
    }
}

ktlint {
    version.set("1.5.0")
    android.set(false)
    ignoreFailures.set(false)
    filter {
        exclude("**/generated/**")
        exclude("**/build/**")
    }
}

tasks.named<Test>("jvmTest") {
    useJUnitPlatform()
    // A test that hangs fails after a minute and is named in the report, instead of the
    // whole run stalling until the build times out. The separate thread lets the limit
    // fire even when the test blocks inside runBlocking.
    systemProperty("junit.jupiter.execution.timeout.default", "60s")
    systemProperty("junit.jupiter.execution.timeout.thread.mode.default", "SEPARATE_THREAD")
    // Bumped from 512m: the integration suite spawns one ktor HttpClient
    // per test (24+ in a single API test class) and 512m caused GC pauses long
    // enough that ktor request timeouts surfaced as ConnectException.
    maxHeapSize = "1024m"
    // Run test classes in parallel JVM forks. Each fork is its own JVM
    // so testcontainers (Chasm, Squid) and Ktor clients live
    // in isolation per fork — no shared-state races possible. Cap at
    // half the CPU count to leave headroom for the Docker daemon and
    // the host build.
    maxParallelForks = (Runtime.getRuntime().availableProcessors() / 2).coerceAtLeast(1)
    reports.junitXml.outputLocation.set(file(".out/reports"))
    // The suite talks to live containers, so a result restored from the
    // build cache would report tests that never ran in this build.
    outputs.cacheIf { false }
    outputs.upToDateWhen { false }
    // Print the runner's own totals so they can be checked against the
    // JUnit XML reports.
    addTestListener(
        object : TestListener {
            override fun beforeSuite(suite: TestDescriptor) {}

            override fun beforeTest(testDescriptor: TestDescriptor) {}

            override fun afterTest(
                testDescriptor: TestDescriptor,
                result: TestResult,
            ) {}

            override fun afterSuite(
                suite: TestDescriptor,
                result: TestResult,
            ) {
                if (suite.parent == null) {
                    println(
                        "Tests run: ${result.testCount}, Failures: ${result.failedTestCount}, " +
                            "Skipped: ${result.skippedTestCount}",
                    )
                }
            }
        },
    )
    // Pass Docker env vars to the forked test JVM for DinD support
    listOf(
        "DOCKER_HOST",
        "TESTCONTAINERS_HOST_OVERRIDE",
        "TC_HOST",
        "TESTCONTAINERS_RYUK_DISABLED",
        "HOST_APP_PATH",
    ).forEach { key ->
        System.getenv(key)?.let { environment(key, it) }
    }
}

tasks.register("test") {
    dependsOn("jvmTest")
}

kover {
    reports {
        total {
            xml {
                xmlFile.set(file(".out/coverage.xml"))
            }
        }
    }
}

// API documentation: Dokka is the standard Kotlin documentation engine.
// Dokka 2.x runs in "V2" mode, where the generation task is `dokkaGenerate`
// (the legacy `dokkaHtml`/`dokkaGfm` V1 tasks are disabled). Output is
// pinned to `.out/docs` and `failOnWarning` is enabled so any undocumented
// public member or unresolved KDoc link fails the build rather than passing
// silently.
dokka {
    dokkaPublications.html {
        outputDirectory.set(layout.projectDirectory.dir(".out/docs"))
        failOnWarning.set(true)
    }
}
