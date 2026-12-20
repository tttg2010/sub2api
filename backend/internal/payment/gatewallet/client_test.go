package gatewallet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testTRONAddress = "T9yD14Nj9j7xAB4dbGeiX9h8unkKHxuWwb"

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// fixture keeps every test offline while still checking that production code
// constructs the fixed Gate origin, path, method and query exactly.
func fixture(t *testing.T, path string, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	localURL, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	c := New("test-key", "test-secret")
	c.now = func() time.Time { return time.Unix(1700000000, 0) }
	serverTransport := server.Client().Transport
	c.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.Scheme != "https" || r.URL.Host != "api.gateio.ws" || r.URL.Path != path || r.Body != nil {
			return nil, errors.New("unexpected target")
		}
		local := r.Clone(r.Context())
		local.URL.Scheme = localURL.Scheme
		local.URL.Host = localURL.Host
		return serverTransport.RoundTrip(local)
	})
	return c
}

func TestValidAddress(t *testing.T) {
	if !ValidAddress(testTRONAddress) {
		t.Fatal("known TRON mainnet address rejected")
	}
	for _, invalid := range []string{
		"",
		"T-test",
		"41" + testTRONAddress[1:],
		testTRONAddress[:33],
		testTRONAddress[:33] + "1",
		strings.Replace(testTRONAddress, "1", "0", 1), // 0 is not Base58.
		"T" + strings.Repeat("1", 33),
	} {
		if ValidAddress(invalid) {
			t.Errorf("invalid address accepted: %q", invalid)
		}
	}
}

func TestCheckDepositsEnabled(t *testing.T) {
	for _, test := range []struct {
		name   string
		body   string
		wantOK bool
	}{
		{
			name:   "exact enabled TRX chain",
			body:   `{"currency":"USDT","chains":[{"name":"ETH","deposit_disabled":true},{"name":"TRX","deposit_disabled":false}]}`,
			wantOK: true,
		},
		{
			name:   "trade disabled does not disable deposits",
			body:   `{"currency":"USDT","trade_disabled":true,"chains":[{"name":"TRX","deposit_disabled":false}]}`,
			wantOK: true,
		},
		{name: "top-level deposit disabled", body: `{"currency":"USDT","deposit_disabled":true,"chains":[{"name":"TRX","deposit_disabled":false}]}`},
		{name: "top-level delisted", body: `{"currency":"USDT","delisted":true,"chains":[{"name":"TRX","deposit_disabled":false}]}`},
		{name: "disabled", body: `{"currency":"USDT","chains":[{"name":"TRX","deposit_disabled":true}]}`},
		{name: "missing flag", body: `{"currency":"USDT","chains":[{"name":"TRX"}]}`},
		{name: "duplicate TRX", body: `{"currency":"USDT","chains":[{"name":"TRX","deposit_disabled":false},{"name":"TRX","deposit_disabled":false}]}`},
		{name: "wrong currency", body: `{"currency":"BTC","chains":[{"name":"TRX","deposit_disabled":false}]}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := fixture(t, currencyPath, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.RawQuery != "" || r.Header.Get("KEY") != "" || r.Header.Get("SIGN") != "" || r.Header.Get("Timestamp") != "" {
					t.Error("public endpoint received private request data")
				}
				_, _ = io.WriteString(w, test.body)
			})
			err := c.CheckDepositsEnabled(t.Context())
			if (err == nil) != test.wantOK {
				t.Fatalf("unexpected status: %v", err)
			}
		})
	}
}

func TestAddressRequiresUniqueValidTRONEntry(t *testing.T) {
	for _, test := range []struct {
		name    string
		entries string
		want    string
	}{
		{
			name:    "select TRX entry",
			entries: fmt.Sprintf(`{"chain":"ETH","address":"wrong"},{"chain":"TRX","address":%q,"obtain_failed":0}`, testTRONAddress),
			want:    testTRONAddress,
		},
		{
			name:    "obtain_failed may be absent",
			entries: fmt.Sprintf(`{"chain":"TRX","address":%q}`, testTRONAddress),
			want:    testTRONAddress,
		},
		{name: "ignore top-level fallback", entries: "", want: ""},
		{name: "wrong chain alias", entries: `{"chain":"TRC20","address":"` + testTRONAddress + `","obtain_failed":0}`},
		{name: "duplicate TRX", entries: fmt.Sprintf(`{"chain":"TRX","address":%q,"obtain_failed":0},{"chain":"TRX","address":%q,"obtain_failed":0}`, testTRONAddress, testTRONAddress)},
		{name: "failed obtain", entries: fmt.Sprintf(`{"chain":"TRX","address":%q,"obtain_failed":1}`, testTRONAddress)},
		{name: "null obtain flag is invalid", entries: fmt.Sprintf(`{"chain":"TRX","address":%q,"obtain_failed":null}`, testTRONAddress)},
		{name: "string obtain flag is invalid", entries: fmt.Sprintf(`{"chain":"TRX","address":%q,"obtain_failed":"0"}`, testTRONAddress)},
		{name: "memo required", entries: fmt.Sprintf(`{"chain":"TRX","address":%q,"obtain_failed":0,"payment_id":"123"}`, testTRONAddress)},
		{name: "invalid address", entries: `{"chain":"TRX","address":"T-test","obtain_failed":0}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := fixture(t, addressPath, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.RawQuery != "currency=USDT" {
					t.Errorf("unexpected query: %q", r.URL.RawQuery)
				}
				_, _ = fmt.Fprintf(w, `{"address":"fallback","currency":"USDT","multichain_addresses":[%s]}`, test.entries)
			})
			got, err := c.Address(t.Context())
			if got != test.want || (err == nil) != (test.want != "") {
				t.Fatalf("address=%q error=%v", got, err)
			}
		})
	}
}

func TestSignedPaginationAndRealFields(t *testing.T) {
	const wantSignature = "94350b35ccd6d2d4c0021a9004e8427c2d0bb8a1ae4b130d15912ec846d21c1ca3e9f3cb767e21d8875f60e20481964fb1e1a923766c7bb10fb182a675834fc3"
	var calls atomic.Int32
	c := fixture(t, depositsPath, func(w http.ResponseWriter, r *http.Request) {
		call := calls.Add(1)
		wantOffset := strconv.Itoa(int((call - 1) * pageSize))
		if r.URL.RawQuery != "currency=USDT&from=100&limit=100&offset="+wantOffset+"&to=200" {
			t.Errorf("unexpected query: %q", r.URL.RawQuery)
		}
		if r.Header.Get("KEY") != "test-key" || r.Header.Get("Timestamp") != "1700000000" || (call == 1 && r.Header.Get("SIGN") != wantSignature) {
			t.Errorf("unexpected signing headers")
		}
		switch call {
		case 1:
			rows := make([]map[string]string, pageSize)
			for i := range rows {
				rows[i] = map[string]string{"id": strconv.Itoa(i), "currency": "USDT", "chain": "ETH"}
			}
			_ = json.NewEncoder(w).Encode(rows)
		case 2:
			_, _ = io.WriteString(w, `[ {"id":"gate-id","txid":"chain-hash","address":"`+testTRONAddress+`","amount":"1.230000","currency":"USDT","chain":"TRX","status":"DONE","timestamp":"200"} ]`)
		default:
			t.Error("unexpected extra page")
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
	got, err := c.Deposits(t.Context(), 100, 200)
	want := Deposit{"chain-hash", testTRONAddress, "1.230000", "USDT", "TRX", "DONE", 200}
	if err != nil || len(got) != 1 || got[0] != want || calls.Load() != 2 {
		t.Fatalf("deposits=%v error=%v calls=%d", got, err, calls.Load())
	}
}

func TestCreditable(t *testing.T) {
	for _, status := range []string{"DONE", "DEP_CREDITED", "PEND", "done", ""} {
		got := (Deposit{Currency: "USDT", Chain: "TRX", Status: status}).Creditable()
		if got != (status == "DONE") {
			t.Errorf("status %q creditable=%v", status, got)
		}
	}
	if (Deposit{Currency: "BTC", Chain: "TRX", Status: "DONE"}).Creditable() {
		t.Error("non-USDT deposit was creditable")
	}
}

func TestParseTimestampNormalizesIntegralNumbers(t *testing.T) {
	for _, test := range []struct {
		raw  string
		want int64
		ok   bool
	}{
		{raw: `"200"`, want: 200, ok: true},
		{raw: `200`, want: 200, ok: true},
		{raw: `200.0`},
		{raw: `2e2`},
		{raw: `"2e2"`},
		{raw: `200.5`},
		{raw: `"200/1"`},
		{raw: `" 200"`},
		{raw: `null`},
		{raw: `9223372036854775808`},
	} {
		got, err := parseTimestamp(json.RawMessage(test.raw))
		if (err == nil) != test.ok || (test.ok && got != test.want) {
			t.Errorf("parseTimestamp(%s) = %d, %v; want %d, ok=%v", test.raw, got, err, test.want, test.ok)
		}
	}
}

func TestDepositsFailureReturnsNoPartialResults(t *testing.T) {
	var calls atomic.Int32
	c := fixture(t, depositsPath, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			rows := make([]map[string]string, pageSize)
			for i := range rows {
				rows[i] = map[string]string{"id": strconv.Itoa(i), "currency": "USDT", "chain": "TRX", "timestamp": "100"}
			}
			_ = json.NewEncoder(w).Encode(rows)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, "private-body test-secret")
	})
	got, err := c.Deposits(t.Context(), 100, 200)
	if got != nil || err == nil || calls.Load() != 2 {
		t.Fatalf("partial result or wrong calls: got=%v err=%v calls=%d", got, err, calls.Load())
	}
	if strings.Contains(err.Error(), "private-body") || strings.Contains(err.Error(), "test-secret") {
		t.Fatal("sensitive response leaked into error")
	}
}

func TestTransportErrorIsRedactedAndContextPreserved(t *testing.T) {
	c := New("test-key", "test-secret")
	c.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New(r.Header.Get("KEY") + r.Header.Get("SIGN") + "private-body")
	})
	if _, err := c.Address(t.Context()); err == nil || err.Error() != "gatewallet: 请求失败" {
		t.Fatalf("transport error was not redacted: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Address(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("context cancellation not preserved: %v", err)
	}
}
