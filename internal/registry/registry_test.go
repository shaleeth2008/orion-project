package registry

import (
	"slices"
	"testing"
	"time"
)

func TestMarkOffline(t *testing.T) {
	const timeout = 10 * time.Second

	tests := []struct {
		name             string
		firstCheckAfter  time.Duration
		secondCheckAfter time.Duration
		reconnect        bool
		wantReturned     []string
		wantAlive        bool
	}{
		{
			name:            "seen 9s ago stays alive",
			firstCheckAfter: 9 * time.Second,
			wantReturned:    nil,
			wantAlive:       true,
		},
		{
			name:            "seen 11s ago flips offline once",
			firstCheckAfter: 11 * time.Second,
			wantReturned:    []string{"agent-1"},
			wantAlive:       false,
		},
		{
			name:             "second check at 12s returns empty slice",
			firstCheckAfter:  11 * time.Second,
			secondCheckAfter: 12 * time.Second,
			wantReturned:     nil,
			wantAlive:        false,
		},
		{
			name:            "heartbeat on offline node flips back to alive",
			firstCheckAfter: 11 * time.Second,
			reconnect:       true,
			wantReturned:    []string{"agent-1"},
			wantAlive:       true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := New()
			base := time.Now()

			// Match your own Upsert arguments if different.
			r.Upsert(Node{
				ID:       "agent-1",
				LastSeen: base,
			})

			got := r.MarkOffline(base.Add(tc.firstCheckAfter), timeout)

			if tc.secondCheckAfter > 0 {
				got = r.MarkOffline(base.Add(tc.secondCheckAfter), timeout)
			}

			if tc.reconnect {
				// Match your own UpdateHeartbeat arguments if different.
				r.UpdateHeartbeat("agent-1", nil, nil, base.Add(12*time.Second))
			}

			if !slices.Equal(got, tc.wantReturned) {
				t.Errorf("MarkOffline() returned %v, want %v", got, tc.wantReturned)
			}

			if r.nodes["agent-1"].Alive != tc.wantAlive {
				t.Errorf("Alive = %v, want %v", r.nodes["agent-1"].Alive, tc.wantAlive)
			}

			if tc.reconnect {
				r.UpdateHeartbeat("agent-1", nil, nil, base.Add(12*time.Second))
			}
		})
	}
}
