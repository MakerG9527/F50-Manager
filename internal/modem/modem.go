// Package modem defines the planned authenticated, read-only integration.
// No endpoint or protocol has been verified. Do not include message bodies.
package modem

import "context"

type Reader interface {
	Status(context.Context) (Status, error)
}

type Status struct {
	Operator, Radio, Signal string
	Roaming                 *bool
	Unread                  *int
}
