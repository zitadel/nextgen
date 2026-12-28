// SPDX-License-Identifier: MIT
module zitadelclient

go 1.25

require (
	cloud.google.com/go v0.121.4
	github.com/andybalholm/brotli v1.2.1
	github.com/google/uuid v1.6.0
	github.com/klauspost/compress v1.18.6
	github.com/shopspring/decimal v1.6.0
	go.opentelemetry.io/otel v1.46.0
	go.opentelemetry.io/otel/metric v1.46.0
	go.opentelemetry.io/otel/trace v1.46.0
)

tool (
	github.com/boumenot/gocover-cobertura
	gotest.tools/gotestsum
	honnef.co/go/tools/cmd/staticcheck
	mvdan.cc/gofumpt
)
