package processor

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"time"
)

type reportRow struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
}

type reportPayload struct {
	Title string      `json:"title"`
	Rows  []reportRow `json:"rows"`
}

type reportResult struct {
	Title        string  `json:"title"`
	RowCount     int     `json:"row_count"`
	Total        float64 `json:"total"`
	Average      float64 `json:"average"`
	CSVBase64    string  `json:"csv_base64"`
	GeneratedAt  string  `json:"generated_at"`
}

// ProcessReportGenerate builds a small CSV report with summary statistics
// over the supplied rows. A real deployment would likely render a PDF or
// push the file to object storage; CSV-in-base64 keeps this project's
// dependency footprint at zero while still exercising a genuinely
// CPU/IO-bound workload worth scheduling resource limits around later.
func ProcessReportGenerate(ctx context.Context, rawPayload json.RawMessage) (json.RawMessage, error) {
	var p reportPayload
	if err := json.Unmarshal(rawPayload, &p); err != nil {
		return nil, fmt.Errorf("invalid payload: %w", err)
	}
	if len(p.Rows) == 0 {
		return nil, fmt.Errorf("report requires at least one row")
	}
	if len(p.Rows) > 100_000 {
		return nil, fmt.Errorf("report exceeds maximum of 100,000 rows")
	}

	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	if err := writer.Write([]string{"label", "value"}); err != nil {
		return nil, fmt.Errorf("writing csv header: %w", err)
	}

	var total float64
	for _, row := range p.Rows {
		if err := writer.Write([]string{row.Label, fmt.Sprintf("%.4f", row.Value)}); err != nil {
			return nil, fmt.Errorf("writing csv row: %w", err)
		}
		total += row.Value
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, fmt.Errorf("flushing csv: %w", err)
	}

	title := p.Title
	if title == "" {
		title = "Untitled Report"
	}

	result := reportResult{
		Title:       title,
		RowCount:    len(p.Rows),
		Total:       total,
		Average:     total / float64(len(p.Rows)),
		CSVBase64:   base64.StdEncoding.EncodeToString(buf.Bytes()),
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
	}
	return json.Marshal(result)
}
