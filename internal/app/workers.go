package app

import "context"

// StartWorkers is a lifecycle hook for background workers added in Fase 2.
func StartWorkers(_ context.Context, _ *Container) func() {
	return func() {}
}
