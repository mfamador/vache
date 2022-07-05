// main package
package main

import (
	"github.com/mfamador/vache/internal/config"
	_ "github.com/mfamador/vache/internal/logger"
	"github.com/mfamador/vache/internal/server"

	"github.com/rs/zerolog/log"
)

func main() {
	log.Info().Msg("Starting Vrummmm Rest Cache (Vache)")

	// Start handling requests
	err := server.Start(config.Config.Server, &config.Config.Cache, &config.Config.Proxy)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to start the HTTP server")
	}
}
