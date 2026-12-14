package database

import "testing"

func TestRequiredSchemaVersion(t *testing.T) {
	v, err := RequiredSchemaVersion()
	if err != nil {
		t.Fatalf("RequiredSchemaVersion() unexpected error: %v", err)
	}
	if v < 3 {
		t.Fatalf("expected embedded schema version >= 3, got %d", v)
	}
}
