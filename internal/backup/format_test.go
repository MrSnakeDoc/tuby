package backup

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestV1FixtureRoundTripIsStable(t *testing.T) {
	want, err := os.ReadFile("testdata/v1.json")
	if err != nil {
		t.Fatalf("read v1 fixture: %v", err)
	}
	var document DocumentV1
	if err := json.Unmarshal(want, &document); err != nil {
		t.Fatalf("decode v1 fixture: %v", err)
	}
	got, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		t.Fatalf("encode v1 fixture: %v", err)
	}
	got = append(got, '\n')
	if string(got) != string(want) {
		t.Fatalf("v1 fixture changed\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestV1IdentityFieldsLeadDocument(t *testing.T) {
	document := NewV1(mustTime(t, "2026-11-27T08:30:00Z"))
	encoded, err := json.Marshal(document)
	if err != nil {
		t.Fatalf("encode v1 document: %v", err)
	}
	wantPrefix := `{"format":"tuby-backup","version":1,"exported_at":"2026-11-27T08:30:00Z"`
	if !strings.HasPrefix(string(encoded), wantPrefix) {
		t.Fatalf("document prefix = %s, want %s", encoded, wantPrefix)
	}
}

func TestNewV1UsesNonNullCollections(t *testing.T) {
	document := NewV1(mustTime(t, "2026-11-27T08:30:00+01:00"))
	if document.ExportedAt.String() != "2026-11-27 07:30:00 +0000 UTC" {
		t.Fatalf("exported at = %s, want UTC", document.ExportedAt)
	}
	if !reflect.DeepEqual(document.Categories, []CategoryV1{}) ||
		!reflect.DeepEqual(document.PreservedVideos, []PreservedVideoV1{}) ||
		!reflect.DeepEqual(document.Reconciliation, []ReconciliationV1{}) {
		t.Fatalf("new document contains nil collections: %#v", document)
	}
}
