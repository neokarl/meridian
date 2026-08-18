// Command docspreview serves the generated framework docs on a local port with
// NO database, so you can open the /docs viewer (and the machine artifacts)
// without booting the full API. For eyeballing the docs only — the real server
// is cmd/api.
//
//	go run ./cmd/docspreview          # then open http://localhost:8090/docs
//	go run ./cmd/docspreview -addr :9000
package main

import (
	"flag"
	"log"

	"github.com/labstack/echo/v4"

	"platform/internal/framework"
)

func main() {
	addr := flag.String("addr", ":8090", "listen address")
	flag.Parse()

	e := echo.New()
	e.HideBanner = true
	framework.RegisterRoutes(e)

	log.Printf("docs preview: open http://localhost%s/docs", *addr)
	log.Fatal(e.Start(*addr))
}
