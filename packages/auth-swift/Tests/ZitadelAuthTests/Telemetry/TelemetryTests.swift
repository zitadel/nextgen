import Testing

@testable import ZitadelAuth

@Test private func MetricNames() {
    let names = [
        ZitadelAttributes.metricDuration, ZitadelAttributes.metricTokenRequests,
        ZitadelAttributes.metricSessionRenewals, ZitadelAttributes.metricGuardResults,
        ZitadelAttributes.metricKeysFetches, ZitadelAttributes.metricCacheLookups,
        ZitadelAttributes.metricProofsRepeated,
    ]
    #expect(Set(names).count == 7)
    for name in names { #expect(name.hasPrefix("zitadel.auth.")) }
}
