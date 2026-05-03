package agent

import (
	"encoding/json"
	"testing"
)

func TestFindMultiColorResponsePositions(t *testing.T) {
	jsonData := `{
		"success": true,
		"found": true,
		"x": 100,
		"y": 200,
		"positions": [[100, 200], [300, 400], [500, 600]]
	}`

	var resp FindMultiColorResponse
	if err := json.Unmarshal([]byte(jsonData), &resp); err != nil {
		t.Fatalf("Failed to unmarshal: %v", err)
	}

	if !resp.Success {
		t.Error("Expected Success to be true")
	}
	if !resp.Found {
		t.Error("Expected Found to be true")
	}
	if resp.X != 100 || resp.Y != 200 {
		t.Errorf("Expected X=100, Y=200, got X=%d, Y=%d", resp.X, resp.Y)
	}
	if len(resp.Positions) != 3 {
		t.Fatalf("Expected 3 positions, got %d", len(resp.Positions))
	}
	if resp.Positions[0][0] != 100 || resp.Positions[0][1] != 200 {
		t.Errorf("Expected first position [100, 200], got %v", resp.Positions[0])
	}
	if resp.Positions[1][0] != 300 || resp.Positions[1][1] != 400 {
		t.Errorf("Expected second position [300, 400], got %v", resp.Positions[1])
	}
	if resp.Positions[2][0] != 500 || resp.Positions[2][1] != 600 {
		t.Errorf("Expected third position [500, 600], got %v", resp.Positions[2])
	}
}

func TestFindMultiColorResponseNoPositions(t *testing.T) {
	jsonData := `{
		"success": true,
		"found": false
	}`

	var resp FindMultiColorResponse
	if err := json.Unmarshal([]byte(jsonData), &resp); err != nil {
		t.Fatalf("Failed to unmarshal: %v", err)
	}

	if resp.Found {
		t.Error("Expected Found to be false")
	}
	if len(resp.Positions) != 0 {
		t.Errorf("Expected 0 positions, got %d", len(resp.Positions))
	}
}

func TestFindMultiColorResponseError(t *testing.T) {
	jsonData := `{
		"success": false,
		"error": "device not found"
	}`

	var resp FindMultiColorResponse
	if err := json.Unmarshal([]byte(jsonData), &resp); err != nil {
		t.Fatalf("Failed to unmarshal: %v", err)
	}

	if resp.Success {
		t.Error("Expected Success to be false")
	}
	if resp.Error != "device not found" {
		t.Errorf("Expected error 'device not found', got '%s'", resp.Error)
	}
}
