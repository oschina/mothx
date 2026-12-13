package desktop

import "testing"

// The list projection formats updatedAt as RFC3339 while a live
// session_info_update uses RFC3339Nano. A string compare ordered the plain
// second after the fractional one within the same second.
func TestSortTaskSessionsParsesTimestamps(t *testing.T) {
	sessions := []listedSession{
		{SessionID: "older-fraction", UpdatedAt: "2026-11-11T09:00:00.500Z"},
		{SessionID: "newer-second", UpdatedAt: "2026-11-11T09:00:01Z"},
		{SessionID: "older-plain", UpdatedAt: "2026-11-11T09:00:00Z"},
	}
	sortTaskSessions(sessions)
	want := []string{"newer-second", "older-fraction", "older-plain"}
	for i, id := range want {
		if sessions[i].SessionID != id {
			t.Fatalf("order[%d] = %q, want %q (all: %+v)", i, sessions[i].SessionID, id, sessions)
		}
	}
}

func TestSortTaskSessionsFallsBackForUnparseableTimestamps(t *testing.T) {
	sessions := []listedSession{
		{SessionID: "bad", UpdatedAt: "not-a-time"},
		{SessionID: "good", UpdatedAt: "2026-11-11T09:00:00Z"},
	}
	sortTaskSessions(sessions)
	if sessions[0].SessionID != "good" {
		t.Fatalf("order = %+v", sessions)
	}
}
