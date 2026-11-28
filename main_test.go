package main

import (
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGetPercentiles(t *testing.T) {
	tests := []struct {
		name   string
		sorted []time.Duration
		p      float64
		want   float64
	}{
		{name: "Empty durations", sorted: nil, p: 0.5, want: 0},
		{name: "Single duration", sorted: []time.Duration{100 * time.Millisecond}, p: 0.99, want: 0.1},
		{name: "Lower edge", sorted: []time.Duration{10 * time.Millisecond, 50 * time.Millisecond, 100 * time.Millisecond}, p: 0, want: 0.01},
		{name: "Upper edge", sorted: []time.Duration{10 * time.Millisecond, 50 * time.Millisecond, 100 * time.Millisecond}, p: 1.5, want: 0.1},

		{name: "Normal P50", sorted: []time.Duration{10 * time.Millisecond, 20 * time.Millisecond, 30 * time.Millisecond, 40 * time.Millisecond, 50 * time.Millisecond, 60 * time.Millisecond, 70 * time.Millisecond, 80 * time.Millisecond, 90 * time.Millisecond, 100 * time.Millisecond}, p: 0.5, want: 0.05},
		{name: "Normal P90", sorted: []time.Duration{10 * time.Millisecond, 20 * time.Millisecond, 30 * time.Millisecond, 40 * time.Millisecond, 50 * time.Millisecond, 60 * time.Millisecond, 70 * time.Millisecond, 80 * time.Millisecond, 90 * time.Millisecond, 100 * time.Millisecond}, p: 0.9, want: 0.09},
		{name: "Normal P95", sorted: []time.Duration{10 * time.Millisecond, 20 * time.Millisecond, 30 * time.Millisecond, 40 * time.Millisecond, 50 * time.Millisecond, 60 * time.Millisecond, 70 * time.Millisecond, 80 * time.Millisecond, 90 * time.Millisecond, 100 * time.Millisecond}, p: 0.95, want: 0.1},
		{name: "Normal P99", sorted: []time.Duration{10 * time.Millisecond, 20 * time.Millisecond, 30 * time.Millisecond, 40 * time.Millisecond, 50 * time.Millisecond, 60 * time.Millisecond, 70 * time.Millisecond, 80 * time.Millisecond, 90 * time.Millisecond, 100 * time.Millisecond}, p: 0.99, want: 0.1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := getPercentiles(tc.sorted, tc.p)

			if math.Abs(got-tc.want) > 1e-9 {
				t.Errorf("getPercentiles(%v, %.4f) = %.4f; want %.4f", tc.sorted, tc.p, got, tc.want)
			}
		})
	}
}

func TestSendRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if r.Header.Get("X-Custom-Header") != "True" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			reqBody, err := io.ReadAll(r.Body)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}

			if string(reqBody) != `{"test":"ping"}` {
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			w.WriteHeader(http.StatusCreated)
			return
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := &http.Client{Timeout: 2 * time.Second}

	t.Run("GET success", func(t *testing.T) {
		res := sendRequest(client, http.MethodGet, server.URL, "", "", "")
		if res.err != nil {
			t.Fatalf("unexpected error: %v", res.err)
		}

		if res.status != http.StatusOK {
			t.Errorf("got status %d; want %d", res.status, http.StatusOK)
		}
	})

	t.Run("POST with body and header", func(t *testing.T) {
		res := sendRequest(client, http.MethodPost, server.URL, `{"test":"ping"}`, "X-Custom-Header", "True")
		if res.err != nil {
			t.Fatalf("unexpected error: %v", res.err)
		}

		if res.status != http.StatusCreated {
			t.Errorf("got status %d; want %d", res.status, http.StatusCreated)
		}
	})

	t.Run("Connection error", func(t *testing.T) {
		closedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusCreated)
				return
			}

			w.WriteHeader(http.StatusOK)
		}))
		closedServer.Close()

		res := sendRequest(client, http.MethodGet, closedServer.URL, "", "", "")
		if res.err == nil {
			t.Errorf("got success response: %d; want Error", res.status)
		}
	})
}
