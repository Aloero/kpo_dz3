package main

import (
	"go.uber.org/dig"
	"log"
	"net/http"
	"vishbuild/internal/gateway/application"
	"vishbuild/internal/gateway/infrastructure"
	"vishbuild/internal/gateway/presentation"
	"vishbuild/internal/shared/httpx"
	"vishbuild/internal/shared/platform"
)

func main() {
	c := dig.New()

	for _, p := range []any{
		httpx.GatewayClient,
		func(c *http.Client) application.StoreClient {
			return infrastructure.NewStoreHTTP(platform.Env("STORE_URL", "http://localhost:8081"), c)
		},
		func(c *http.Client) application.AnalysisClient {
			return infrastructure.NewAnalysisHTTP(platform.Env("ANALYSIS_URL", "http://localhost:8082"), c)
		},
		application.NewOrchestrator,
		presentation.NewHandler} {
		if e := c.Provide(p); e != nil {
			log.Fatal(e)
		}
	}

	if e := c.Invoke(func(h http.Handler) error {
		return httpx.ServeGateway(platform.Env("ADDR", ":8080"), h)
	}); e != nil {
		log.Fatal(e)
	}
}
