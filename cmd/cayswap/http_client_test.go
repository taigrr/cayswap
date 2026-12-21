package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPostKeySwapRejectsInvalidEndpoint(t *testing.T) {
	for _, endpoint := range []string{"[::1", "hub.invalid:bad-port", "hub.invalid\n"} {
		t.Run(endpoint, func(t *testing.T) {
			resp, err := postKeySwap(context.Background(), endpoint, "test-key", nil)
			if resp != nil || err == nil || !strings.Contains(err.Error(), "building request:") {
				t.Fatalf("response = %v, error = %v; want request construction error", resp, err)
			}
		})
	}
}

func TestPostKeySwapPreservesCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	resp, err := postKeySwap(ctx, "127.0.0.1:1", "test-key", nil)
	if resp != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("response = %v, error = %v; want context.Canceled", resp, err)
	}
}

func TestPostKeySwapCancelsInFlightRequest(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Errorf("read request body: %v", err)
			return
		}
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		resp, err := postKeySwap(ctx, strings.TrimPrefix(server.URL, "http://"), "test-key", []byte(`{}`))
		if resp != nil {
			_ = resp.Body.Close()
		}
		result <- err
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("server did not receive request")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("request did not stop after cancellation")
	}
}

func TestPostKeySwapPreservesHTTPErrorResponse(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusExpectationFailed, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			const body = "server error details\n"
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				_, _ = io.WriteString(w, body)
			}))
			defer server.Close()
			resp, err := postKeySwap(context.Background(), strings.TrimPrefix(server.URL, "http://"), "test-key", nil)
			if err != nil {
				t.Fatalf("postKeySwap: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()
			received, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatalf("read response: %v", err)
			}
			if resp.StatusCode != status || string(received) != body {
				t.Fatalf("response = %d %q, want %d %q", resp.StatusCode, received, status, body)
			}
		})
	}
}
