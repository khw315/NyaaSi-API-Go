package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	docs "github.com/khw315/NyaaSi-API-Go/docs"
	"github.com/khw315/NyaaSi-API-Go/internal/httpapi"
	"github.com/khw315/NyaaSi-API-Go/pkg/scraper"
)

// @title           Nyaa-API
// @version         1.0.0
// @description     (Unofficial) Nyaa & Sukebei API built with Go
// @license.name    GPL-3.0 License
// @license.url     https://github.com/khw315/NyaaSi-API-Go/blob/master/LICENSE
// @BasePath        /

func main() {
	// Set dynamic empty host so Swagger UI sends relative requests matching any port/domain.
	docs.SwaggerInfo.Host = ""

	nyaaClient := scraper.NewClient(scraper.NyaaSite)
	sukebeiClient := scraper.NewClient(scraper.SukebeiSite)
	handler := httpapi.NewHandler(nyaaClient, sukebeiClient)

	port := os.Getenv("PORT")
	if port == "" {
		port = "88"
	}

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%s", port),
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("Starting NyaaSi API (Go) server on port %s...", port)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}
