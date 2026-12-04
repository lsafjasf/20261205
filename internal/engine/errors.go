package engine

import "fmt"

func errUnknownMessage(id string) error {
	return fmt.Errorf("engine: unknown message %q", id)
}
