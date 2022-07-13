// Package test for the application
package test

import (
	"errors"
	"testing"
)

// ExpectThen returns the next func
func ExpectThen(msg string, next func() error) error {
	if msg != "" {
		return errors.New(msg)
	}
	return next()
}

// Expect returns the next func
func Expect(msg string) error {
	if msg != "" {
		return errors.New(msg)
	}
	return nil
}

// DoThen returns the next func
func DoThen(err error, next func() error) error {
	if err != nil {
		return err
	}
	return next()
}

// ScenarioData holds data from scenario
type ScenarioData struct {
}

// World holds global vars to be used in tests
type World struct {
	serverURL string
	client    *Client
	data      *ScenarioData
	t         *testing.T
}

// NewWorld creates a new World structure
func NewWorld(t *testing.T, serverURL string) *World {
	return &World{
		serverURL: serverURL,
		client:    NewHTTPClient(serverURL),
		data:      &ScenarioData{},
		t:         t,
	}
}

// NewData clears the Data
func (w *World) NewData() {
	w.data = &ScenarioData{}
}
