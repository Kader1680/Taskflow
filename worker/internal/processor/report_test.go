package processor

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestProcessReportGenerate(t *testing.T) {
	payload := json.RawMessage(`{
		"title": "Test Report",
		"rows": [{"label": "a", "value": 1}, {"label": "b", "value": 3}]
	}`)

	resultBytes, err := ProcessReportGenerate(context.Background(), payload)
	if err != nil {
		t.Fatalf("ProcessReportGenerate returned error: %v", err)
	}

	var result reportResult
	if err := json.Unmarshal(resultBytes, &result); err != nil {
		t.Fatalf("failed to unmarshal result: %v", err)
	}

	if result.RowCount != 2 {
		t.Errorf("expected row count 2, got %d", result.RowCount)
	}
	if result.Total != 4 {
		t.Errorf("expected total 4, got %f", result.Total)
	}
	if result.Average != 2 {
		t.Errorf("expected average 2, got %f", result.Average)
	}

	csvBytes, err := base64.StdEncoding.DecodeString(result.CSVBase64)
	if err != nil {
		t.Fatalf("failed to decode csv: %v", err)
	}
	if !strings.Contains(string(csvBytes), "label,value") {
		t.Errorf("expected csv header in output, got: %s", csvBytes)
	}
}

func TestProcessReportGenerateRejectsEmptyRows(t *testing.T) {
	payload := json.RawMessage(`{"title": "Empty", "rows": []}`)
	_, err := ProcessReportGenerate(context.Background(), payload)
	if err == nil {
		t.Fatal("expected an error for a report with no rows")
	}
}

func TestProcessReportGenerateRejectsInvalidJSON(t *testing.T) {
	payload := json.RawMessage(`not valid json`)
	_, err := ProcessReportGenerate(context.Background(), payload)
	if err == nil {
		t.Fatal("expected an error for invalid payload JSON")
	}
}
