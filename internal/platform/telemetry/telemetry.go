// Package telemetry sends OpenTelemetry metrics (HTTP server and Go runtime) to PostHog.
package telemetry

import (
	"context"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
)

// Setup installs the global meter provider, which exports to PostHog's OTLP endpoint every minute, and starts
// runtime metrics. An empty key does nothing: the global provider stays a no-op. Call the returned func on exit
// to flush the last batch.
func Setup(ctx context.Context, key, host, version string) (shutdown func(context.Context) error, err error) {
	if key == "" {
		return func(context.Context) error { return nil }, nil
	}
	exp, err := otlpmetrichttp.New(ctx,
		otlpmetrichttp.WithEndpointURL(host+"/i/v1/metrics"),
		otlpmetrichttp.WithHeaders(map[string]string{"Authorization": "Bearer " + key}))
	if err != nil {
		return nil, err
	}
	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exp, sdkmetric.WithInterval(time.Minute))),
		sdkmetric.WithResource(resource.NewSchemaless(
			attribute.String("service.name", "kukijar"),
			attribute.String("service.version", version))))
	otel.SetMeterProvider(mp)
	if err := runtime.Start(); err != nil {
		return nil, err
	}
	return mp.Shutdown, nil
}
