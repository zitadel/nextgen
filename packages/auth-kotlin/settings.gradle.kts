pluginManagement {
    repositories {
        gradlePluginPortal()
        mavenCentral()
    }
}

dependencyResolutionManagement {
    repositories {
        mavenCentral()
    }
}

rootProject.name = "auth-kotlin"

include("core", "mcp")

include("example-api", "example-web", "example-hosted", "example-mcp")

project(":example-api").projectDir = file("examples/api")

project(":example-web").projectDir = file("examples/web")

project(":example-hosted").projectDir = file("examples/hosted")

project(":example-mcp").projectDir = file("examples/mcp")
