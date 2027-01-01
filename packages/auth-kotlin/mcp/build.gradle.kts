dependencies {
    implementation(project(":core"))
    implementation("io.modelcontextprotocol:kotlin-sdk-server:0.17.0")
    implementation("io.modelcontextprotocol:kotlin-sdk-client:0.17.0")
    testImplementation("io.ktor:ktor-server-test-host:3.6.1")
    testImplementation(kotlin("test"))
}
