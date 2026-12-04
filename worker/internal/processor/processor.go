package processor

import (
	"context"
	"encoding/json"
	"fmt"

	"taskflow/worker/internal/models"
)

// Processor executes one unit of work and returns a JSON-serializable
// result or an error. Errors are treated as potentially retryable by the
// caller; processors should return a descriptive error, not swallow it.
type Processor func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error)

var registry = map[models.JobType]Processor{
	models.JobTypeImageResize:    ProcessImageResize,
	models.JobTypeReportGenerate: ProcessReportGenerate,
}

func For(jobType models.JobType) (Processor, error) {
	p, ok := registry[jobType]
	if !ok {
		return nil, fmt.Errorf("no processor registered for job type %q", jobType)
	}
	return p, nil
}
