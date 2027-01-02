package probe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBreaker(t *testing.T) {
	good, bad, few := Window{60, 0}, Window{60, 30}, Window{10, 10}
	tests := []struct {
		name    string
		windows []Window
		control float64
		want    Outcome
	}{
		{"healthy", []Window{good, good}, 0, Pass},
		{"two bad windows trip", []Window{bad, bad}, 0, Trip},
		{"one blip does not", []Window{bad, good, good}, 0, Pass},
		{"old config fails too", []Window{bad, bad}, 0.5, Inconclusive},
		{"too few samples", []Window{few, few, few}, 0, Inconclusive},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b Breaker
			for _, w := range tt.windows {
				if b.Add(w, tt.control) {
					break
				}
			}
			if got := b.Result(); got != tt.want {
				t.Fatalf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestObserve(t *testing.T) {
	serve := func(code int) Target {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
		}))
		t.Cleanup(s.Close)
		return Target{URL: s.URL, Hosts: []string{"shop.test"}}
	}
	p := Prober{Rate: 200, Duration: time.Second, Window: 400 * time.Millisecond, Token: "t"}
	healthy := serve(http.StatusOK)
	tests := []struct {
		name string
		cand Target
		want Outcome
	}{
		{"healthy passes", serve(http.StatusOK), Pass},
		{"5xx trips", serve(http.StatusBadGateway), Trip},
		{"nothing listening trips", Target{URL: "http://127.0.0.1:1", Hosts: []string{"a"}}, Trip},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := p.Observe(context.Background(), Observation{Candidate: tt.cand, Control: &healthy})
			if got.Outcome != tt.want {
				t.Fatalf("got %+v", got)
			}
		})
	}
}
