// Package test for common integration tests environment setup
package test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/ory/dockertest/v3/docker"

	"github.com/go-redis/redis/v8"
	"github.com/ory/dockertest/v3"
	"github.com/rs/zerolog/log"
)

// DockerEnvironment interface defines the env for dockertest
type DockerEnvironment interface {
	StartContainers(...ContainerType) (map[ContainerType]*Container, error)
	SetExpire(uint)
	SetMaxWait(time.Duration)
	PurgeContainers()
}

type dockerTestContainer struct {
	auth    docker.AuthConfiguration
	pool    *dockertest.Pool
	Expire  uint
	MaxWait time.Duration
}

// NewDockerTestContainer builds a new dockerTestContainer
func NewDockerTestContainer(pool *dockertest.Pool) *dockerTestContainer { // nolint
	return &dockerTestContainer{
		docker.AuthConfiguration{},
		pool,
		900,
		60,
	}
}

// RunRedis starts a redis container
func (d *dockerTestContainer) RunRedis(pool *dockertest.Pool) (*dockertest.Resource, *int, error) {
	redisPort, err := GetFreePort()
	if err != nil {
		return nil, nil, err
	}
	redisPortStr := strconv.Itoa(redisPort)

	redisC, err := pool.RunWithOptions(&dockertest.RunOptions{
		Repository:   "redis",
		Tag:          "latest",
		ExposedPorts: []string{"6379/tcp"},
		PortBindings: map[docker.Port][]docker.PortBinding{
			"6379/tcp": {{HostIP: "", HostPort: redisPortStr}},
		},
	})

	if err != nil {
		return nil, nil, err
	}
	if eerr := redisC.Expire(d.Expire); eerr != nil {
		return nil, nil, eerr
	}
	var db *redis.Client
	if eerr := pool.Retry(func() error {
		db = redis.NewClient(&redis.Options{
			Addr: fmt.Sprintf("localhost:%s", redisPortStr),
		})
		return db.Ping(context.Background()).Err()
	}); eerr != nil {
		log.Error().Msgf("Could not connect to docker: %s", eerr)
		return nil, nil, eerr
	}

	return redisC, &redisPort, nil
}

// NewDockerEnvironment instantiates a new env
func NewDockerEnvironment() (DockerEnvironment, error) {
	var err error
	var pool *dockertest.Pool
	if pool, err = dockertest.NewPool(""); err != nil {
		log.Error().Msgf("could not connect to docker: %v", err)
		return nil, err
	}

	return &dockerEnvironment{
		pool:    pool,
		expire:  120,
		maxWait: time.Minute,
	}, nil
}

// DockerEnvironment is the instance for the docker test environment
type dockerEnvironment struct {
	containers map[ContainerType]*Container
	pool       *dockertest.Pool
	expire     uint
	maxWait    time.Duration
}

// Container holds the Container resource/port
type Container struct {
	Resource   *dockertest.Resource
	GRPCPort   *int
	RESTPort   *int
	DockerPort *int
}

// ContainerType enum for container types
type ContainerType string

func SetEnvVars(envVars map[string]string) error { //nolint
	for key, value := range envVars {
		if err := os.Setenv(key, value); err != nil {
			log.Error().Msg(fmt.Sprintf("error setting env var: %v", err))
			return err
		}
	}
	return nil
}

// GetFreePort gets a free TCP port
func GetFreePort() (int, error) {
	addr, err := net.ResolveTCPAddr("tcp", "localhost:0")
	if err != nil {
		return 0, err
	}
	listener, err := net.ListenTCP("tcp", addr)
	if err != nil {
		return 0, err
	}
	defer listener.Close() //nolint
	return listener.Addr().(*net.TCPAddr).Port, nil
}

const (
	// Redis enum
	Redis ContainerType = "redis"
)

// SetExpire sets the container expiration time
func (de *dockerEnvironment) SetExpire(e uint) {
	de.expire = e
}

// SetMaxWait sets the retry time
func (de *dockerEnvironment) SetMaxWait(d time.Duration) {
	de.pool.MaxWait = d
}

// StartContainers starts the docker containers
func (de *dockerEnvironment) StartContainers(types ...ContainerType) (map[ContainerType]*Container, error) { //nolint:funlen,gocyclo
	dt := NewDockerTestContainer(de.pool)
	dt.Expire = de.expire
	dt.MaxWait = de.maxWait
	de.containers = make(map[ContainerType]*Container)
	for _, containerType := range types {
		switch containerType {
		case Redis:
			redisc, redisPort, err := dt.RunRedis(de.pool)
			if err != nil {
				return nil, fmt.Errorf("could not start redis: %v", err)
			}
			de.containers[Redis] = &Container{Resource: redisc, RESTPort: redisPort}
		default:
			return nil, errors.New("invalid container type")
		}
	}

	if de.containers == nil {
		log.Error().Msg("could not start containers")
		return nil, errors.New("could not start containers")
	}

	return de.containers, nil
}

// PurgeContainers purges the docker containers
func (de *dockerEnvironment) PurgeContainers() {
	for _, resource := range de.containers {
		if perr := de.pool.Purge(resource.Resource); perr != nil {
			log.Error().Msg("could not purge zookeeper")
		}
	}
	time.Sleep(time.Second)
}
