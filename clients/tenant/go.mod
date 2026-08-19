module platform/clients/tenant

go 1.26.2

require (
	google.golang.org/grpc v1.81.1
	google.golang.org/protobuf v1.36.11
	github.com/neokarl/sdk-go v0.0.0-00010101000000-000000000000
)

require (
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/go-logr/logr v1.4.3 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/sony/gobreaker v1.0.0 // indirect
	go.opentelemetry.io/auto/sdk v1.2.1 // indirect
	go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc v0.69.0 // indirect
	go.opentelemetry.io/otel v1.44.0 // indirect
	go.opentelemetry.io/otel/metric v1.44.0 // indirect
	go.opentelemetry.io/otel/trace v1.44.0 // indirect
	golang.org/x/net v0.57.0 // indirect
	golang.org/x/sys v0.47.0 // indirect
	golang.org/x/text v0.40.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260526163538-3dc84a4a5aaa // indirect
)

// github.com/neokarl/sdk-go is not published or tagged yet, so point it at the SDK
// module in the sibling platform repo. In this repo the workspace (go.work)
// overrides this; the replace is for standalone tidy and external consumers.
// Remove it once a version is tagged and the vanity path resolves.
replace github.com/neokarl/sdk-go => ../../../../platform/sdk/go
