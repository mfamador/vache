// Package repository defines the entity interface to interact with a data source
package repository

import (
	"time"

	"github.com/mfamador/vache/internal/model"
)

// Cache exposes the interface to access a data source
type Cache interface {
	Fetch(string) (*model.Response, error)
	Store(string, *model.Response, time.Duration) bool
}
