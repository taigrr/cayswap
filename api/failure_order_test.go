package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/taigrr/cayswap/types"
)

// A rejected exchange must stop before any later configuration operation.
func TestReceiveKeyFailureOrder(t *testing.T) {
	cases := []struct {
		name   string
		failAt string
		body   string
		status int
		calls  []string
	}{
		{"unauthorized malformed body", "authorize", "{", http.StatusUnauthorized, []string{"authorize"}},
		{"malformed JSON", "decode", "{", http.StatusBadRequest, []string{"authorize"}},
		{"existing peer", "exists", `{"PubKey":"client","IPAddr":"10.0.0.2/32"}`, http.StatusExpectationFailed, []string{"authorize", "exists"}},
		{"local configuration failure", "generate", `{}`, http.StatusInternalServerError, []string{"authorize", "exists", "generate"}},
		{"response encoding failure", "marshal", `{}`, http.StatusInternalServerError, []string{"authorize", "exists", "generate", "reduce", "marshal"}},
		{"peer write failure", "add", `{}`, http.StatusInternalServerError, []string{"authorize", "exists", "generate", "reduce", "marshal", "add"}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			resetAPIHooks()
			t.Cleanup(resetAPIHooks)
			var calls []string
			failure := errors.New("internal detail must not reach the client")
			isAuthorized = func(key string) bool {
				calls = append(calls, "authorize")
				if key != "test-key" {
					t.Errorf("authorization key = %q", key)
				}
				return test.failAt != "authorize"
			}
			clientExists = func(pubKey, ipAddr string) bool {
				calls = append(calls, "exists")
				if test.failAt == "exists" && (pubKey != "client" || ipAddr != "10.0.0.2/32") {
					t.Errorf("peer lookup = %q, %q", pubKey, ipAddr)
				}
				return test.failAt == "exists"
			}
			generateReq = func() (types.Request, error) {
				calls = append(calls, "generate")
				if test.failAt == "generate" {
					return types.Request{}, failure
				}
				return types.Request{IPAddr: "10.0.0.1/24"}, nil
			}
			reduceIP = func(ipAddr string) string { calls = append(calls, "reduce"); return ipAddr }
			marshalJSON = func(value any) ([]byte, error) {
				calls = append(calls, "marshal")
				if test.failAt == "marshal" {
					return nil, failure
				}
				return defaultMarshalJSON(value)
			}
			clientAdd = func(types.Request) error { calls = append(calls, "add"); return failure }
			SetRestartEnabled(false)
			request := httptest.NewRequest(http.MethodPost, "/key", strings.NewReader(test.body))
			request.Header.Set("key", "test-key")
			response := httptest.NewRecorder()
			NewRouter().ServeHTTP(response, request)
			if response.Code != test.status {
				t.Errorf("status = %d, want %d", response.Code, test.status)
			}
			if want := http.StatusText(test.status) + "\n"; response.Body.String() != want {
				t.Errorf("body = %q, want %q", response.Body.String(), want)
			}
			if !reflect.DeepEqual(calls, test.calls) {
				t.Errorf("calls = %v, want %v", calls, test.calls)
			}

		})
	}
}
