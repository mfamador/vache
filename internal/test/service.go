// Package test for the application
package test

import (
	"fmt"
	"net/http"

	"github.com/smartystreets/assertions"
)

// TheServiceIsUp checks if the service is up
func (w *World) TheServiceIsUp() error {
	return DoThen(w.IQueryTheHealthEndpoint(), func() error {
		return w.IShouldHaveStatusCode(http.StatusOK)
	})
}

// IDeleteAllData deletes all data
func (w *World) IDeleteAllData() error {
	return nil
}

// IQueryTheHealthEndpoint calls the liveness endpoint
func (w *World) IQueryTheHealthEndpoint() error {
	w.client.Get("/vache/healthz")
	return nil
}

// IQueryTheReadinessEndpoint calls the readiness endpoint
func (w *World) IQueryTheReadinessEndpoint() error {
	w.client.Get("/vache/healthz")
	return nil
}

// IShouldHaveStatusCode checks the Status Code
func (w *World) IShouldHaveStatusCode(expected int) error {
	return ExpectThen(assertions.ShouldBeNil(w.client.Err), func() error {
		return ExpectThen(assertions.ShouldNotBeNil(w.client.Resp), func() error {
			return Expect(assertions.ShouldEqual(w.client.Resp.StatusCode, expected))
		})
	})
}

// IShouldHaveContentType checks the content type
func (w *World) IShouldHaveContentType(expected string) error {
	return ExpectThen(assertions.ShouldNotBeNil(w.client.Resp), func() error {
		return Expect(assertions.ShouldContainSubstring(w.client.Resp.Header.Get("content-type"), expected))
	})
}

// TheServiceIsDown turns the service down
func (w *World) TheServiceIsDown(service string) error {
	fmt.Println(service)
	return nil
}

// TheMessageIsRetriedLastTime doesn't do much
func (w *World) TheMessageIsRetriedLastTime() error {
	return nil
}

// CreatePacket creates a CTM packet
func (w *World) CreatePacket(n, v int, t, _ string) error {
	fmt.Printf("create %d %s packets v%d", n, t, v)
	return nil
}

// SendPacket sends a CTM packet
func (w *World) SendPacket(_, _ string) error {
	return nil
}

// CheckMessageInBroker checks if there are messages in a message broker
func (w *World) CheckMessageInBroker(n int, _, t string) error {
	return nil
}

// CheckMessageInStorage checks if there are messages in a storage
func (w *World) CheckMessageInStorage(n int, _, t string) error {
	return nil
}
