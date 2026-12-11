package client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bedag/storagegrid-sdk-go/models"
)

type countingTransport struct {
	calls atomic.Int32
	next  http.RoundTripper
}

func (t *countingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.calls.Add(1)
	return t.next.RoundTrip(req)
}

func TestNewClientDoesNotTouchDefaultClient(t *testing.T) {
	before := http.DefaultClient.Transport

	c1, err := newClient(WithEndpoint("grid.example.com"), WithSkipSSL())
	if err != nil {
		t.Fatal(err)
	}
	c2, err := newClient(WithEndpoint("grid.example.com"))
	if err != nil {
		t.Fatal(err)
	}

	if http.DefaultClient.Transport != before {
		t.Fatal("http.DefaultClient.Transport was modified")
	}
	if c1.httpClient == c2.httpClient || c1.httpClient == http.DefaultClient {
		t.Fatal("clients must not share an http.Client")
	}
	if !c1.httpClient.Transport.(*http.Transport).TLSClientConfig.InsecureSkipVerify {
		t.Error("WithSkipSSL client should skip TLS verification")
	}
	if c2.httpClient.Transport.(*http.Transport).TLSClientConfig.InsecureSkipVerify {
		t.Error("client without WithSkipSSL must verify TLS")
	}
}

func TestWithHTTPClientIsUsed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	rt := &countingTransport{next: http.DefaultTransport}
	hc := &http.Client{Transport: rt}
	c, err := newClient(WithEndpoint(srv.URL), WithHTTPClient(hc))
	if err != nil {
		t.Fatal(err)
	}

	resp, err := c.DoUnparsed(context.Background(), http.MethodPost, "/authorize", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if got := rt.calls.Load(); got != 1 {
		t.Errorf("expected 1 call through the provided transport, got %d", got)
	}
	if hc.Transport != rt {
		t.Error("provided client's Transport must not be replaced")
	}
}

func TestWithHTTPClientRejectsSkipSSL(t *testing.T) {
	if _, err := newClient(WithEndpoint("grid.example.com"), WithHTTPClient(&http.Client{}), WithSkipSSL()); err == nil {
		t.Fatal("expected an error when combining WithHTTPClient and WithSkipSSL")
	}
}

func TestRequestHonorsContext(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c, err := newClient(WithEndpoint(srv.URL))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := c.DoUnparsed(ctx, http.MethodPost, "/authorize", nil); err == nil {
		t.Fatal("expected an error for a canceled context")
	}
	if hits.Load() != 0 {
		t.Error("request must not reach the server after the context was canceled")
	}
}

func TestConcurrentRequestsReadTokenSafely(t *testing.T) {
	var logins atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/authorize") {
			n := logins.Add(1)
			// An already expired token makes every request log in again, so token writes and reads overlap.
			w.Header().Set("Expires", time.Now().Add(-time.Minute).UTC().Format("Mon, 02 Jan 2006 15:04:05 GMT"))
			fmt.Fprintf(w, `{"data":"token-%d"}`, n)
			return
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer token-") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c, err := newClient(WithEndpoint(srv.URL), WithCredentials(&models.Credentials{}))
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			resp, err := c.DoUnparsed(context.Background(), http.MethodGet, "/grid/accounts", nil)
			if err != nil {
				t.Error(err)
				return
			}
			resp.Body.Close()
		})
	}
	wg.Wait()
}

func TestAPIErrorIncludesResponseDetails(t *testing.T) {
	cases := map[string]struct {
		body string
		want string
	}{
		"storagegrid error body": {
			body: `{"code":422,"status":"error","message":{"text":"The request contains invalid values"},"errors":[{"field":"name","text":"must be at most 64 characters"}]}`,
			want: "API error: 422 Unprocessable Entity (code: 422): The request contains invalid values (name: must be at most 64 characters)",
		},
		"non-json body": {
			body: "upstream unavailable\n",
			want: "API error: 422 Unprocessable Entity (code: 422): upstream unavailable",
		},
		"empty body": {
			body: "",
			want: "API error: 422 Unprocessable Entity (code: 422)",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusUnprocessableEntity)
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()

			c, err := newClient(WithEndpoint(srv.URL))
			if err != nil {
				t.Fatal(err)
			}
			_, err = c.DoUnparsed(context.Background(), http.MethodPost, "/authorize", nil)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}
