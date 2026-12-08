package main

import (
	"database/sql"
	"go.uber.org/dig"
	"log"
	"net/http"
	"vishbuild/internal/analysis/application"
	"vishbuild/internal/analysis/domain"
	"vishbuild/internal/analysis/infrastructure"
	"vishbuild/internal/analysis/presentation"
	"vishbuild/internal/shared/httpx"
	"vishbuild/internal/shared/platform"
)

type Strategies struct {
	dig.In
	All []domain.BuildStrategy `group:"strategies"`
}

func main() {
	c := dig.New()

	for _, p := range []any{
		platform.OpenDB,
		httpx.Client,
		func(db *sql.DB) (application.Repository, error) { return infrastructure.NewPostgres(db) },
		func(c *http.Client) application.StoreClient {
			return infrastructure.NewStoreHTTP(platform.Env("STORE_URL", "http://localhost:8081"), c)
		},
		func() application.IDGenerator { return platform.NewID },
		func(s Strategies) (*application.Registry, error) { return application.NewRegistry(s.All) },
		application.NewService,
		presentation.NewHandler} {
		if e := c.Provide(p); e != nil {
			log.Fatal(e)
		}
	}

	for _, p := range []any{
		func() domain.BuildStrategy { return domain.Basic{} },
		func() domain.BuildStrategy { return domain.GoModule{} },
		func() domain.BuildStrategy { return domain.GoApplication{} }} {
		if e := c.Provide(p, dig.Group("strategies")); e != nil {
			log.Fatal(e)
		}
	}

	if e := c.Invoke(func(h http.Handler, db *sql.DB) error {
		defer db.Close()
		return httpx.Serve(platform.Env("ADDR", ":8082"), h)
	}); e != nil {
		log.Fatal(e)
	}
}
