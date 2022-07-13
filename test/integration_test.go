// test package for the application
package test

import (
	"context"
	"flag"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/cucumber/godog/colors"

	"github.com/cucumber/godog"
	conf "github.com/mfamador/vache/internal/config"
	"github.com/mfamador/vache/internal/server"
	. "github.com/mfamador/vache/internal/test"
	"github.com/rs/zerolog/log"
)

func init() {
	godog.BindCommandLineFlags("godog.", &opts)
}

var (
	opts = godog.Options{Output: colors.Colored(os.Stdout)}
	w    *World
	tt   testing.T
)

func run(m *testing.M, testSuite godog.TestSuite) { //nolint
	flag.Parse()
	opts.Paths = flag.Args()
	os.Args = []string{""}
}

func Test_ATtest(t *testing.T) {
	tt = *t //nolint
}

func TestMain(m *testing.M) {
	run(m, godog.TestSuite{
		Name:                 "vache",
		TestSuiteInitializer: InitializeTestSuite,
		ScenarioInitializer:  InitializeScenario,
	})
}

func InitializeTestSuite(ctx *godog.TestSuiteContext) {
	// start containers
	dockerEnv, err := NewDockerEnvironment()
	if err != nil {
		panic(err)
	}
	c, err := dockerEnv.StartContainers(
		Redis,
	)
	if err != nil {
		log.Error().Msg(fmt.Sprintf("error starting docker containers: %v", err))
		dockerEnv.PurgeContainers()
		panic(err)
	}
	// set environment variables
	err = SetEnvVars(map[string]string{
		"REDIS_PORT": fmt.Sprintf("http://localhost:%d", *c[Redis].RESTPort),
	})
	if err != nil {
		log.Error().Msg(fmt.Sprintf("error setting environment variables: %v", err))
		dockerEnv.PurgeContainers()
		panic(err)
	}
	conf.Config.Cache.Redis.Host = "localhost"
	conf.Config.Cache.Redis.Port = *c[Redis].RESTPort
	conf.Config.Cache.Redis.Kind = "simple"
	conf.Config.Server.Port, err = GetFreePort()
	if err != nil {
		log.Error().Msg(fmt.Sprintf("error setting free port: %v", err))
		dockerEnv.PurgeContainers()
		panic(err)
	}
	serverURL := fmt.Sprintf("http://localhost:%d", conf.Config.Server.Port)
	go func() {
		// Start handling requests
		err := server.Start(conf.Config.Server, &conf.Config.Cache, &conf.Config.Proxy)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to start the HTTP server")
		}
	}()
	time.Sleep(time.Second)
	// create World object to keep integration tests state
	w = NewWorld(&tt, serverURL)
	ctx.BeforeSuite(func() {
		err := w.TheServiceIsUp()
		if err != nil {
			log.Error().AnErr("Error before scenario:", err)
		}
	})
	ctx.AfterSuite(func() {
		dockerEnv.PurgeContainers()
	})
}

func InitializeScenario(ctx *godog.ScenarioContext) {
	ctx.Before(func(ctx context.Context, sc *godog.Scenario) (context.Context, error) {
		// clean integration tests data before each scenario
		w.NewData()
		return ctx, nil
	})

	ctx.Step(`^I query the health endpoint$`, w.IQueryTheHealthEndpoint)
	ctx.Step(`^I query the readiness endpoint$`, w.IQueryTheReadinessEndpoint)
	ctx.Step(`^I should have status code (\d+)$`, w.IShouldHaveStatusCode)
}
