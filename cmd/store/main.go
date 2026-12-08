package main

import (
	"database/sql"
	"go.uber.org/dig"
	"log"
	"net/http"
	"vishbuild/internal/shared/httpx"
	"vishbuild/internal/shared/platform"
	"vishbuild/internal/store/application"
	"vishbuild/internal/store/infrastructure"
	"vishbuild/internal/store/presentation"
)

func main() {
	c := dig.New()

	for _, p := range []any{
		platform.OpenDB,
		func(db *sql.DB) (application.Repository, error) { return infrastructure.NewPostgres(db) },
		func() (application.FileStorage, error) {
			return infrastructure.NewLocalFiles(platform.Env("ARTIFACT_DIR", "./artifacts"))
		},
		application.NewService,
		presentation.NewHandler} {
		if e := c.Provide(p); e != nil {
			log.Fatal(e)
		}
	}

	if e := c.Invoke(func(h http.Handler, db *sql.DB) error {
		defer db.Close()
		return httpx.Serve(platform.Env("ADDR", ":8081"), h)
	}); e != nil {
		log.Fatal(e)
	}
}
