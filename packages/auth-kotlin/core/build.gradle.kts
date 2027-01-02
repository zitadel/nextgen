dependencies {
    compileOnly("io.ktor:ktor-server-core:3.6.1")
    compileOnly("io.ktor:ktor-server-auth:3.6.1")
    testImplementation("io.ktor:ktor-server-core:3.6.1")
    testImplementation("io.ktor:ktor-server-auth:3.6.1")
    testImplementation("io.ktor:ktor-server-test-host:3.6.1")
    testImplementation(kotlin("test"))
}
