package tronwallet

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	testAddress = "T9yD14Nj9j7xAB4dbGeiX9h8unkKHxuWwb" // zero payload
	testTx      = "e42a313689d62f6ea77dacb2a1a28678049b43f4c0002a6767cc04b6e793f61c"
)

type roundTrip func(*http.Request) (int, string)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	code, body := f(r)
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func offline(f roundTrip) *Client {
	c := New("test-key")
	c.http.Transport = f
	c.now = func() time.Time { return time.Unix(1000, 0) }
	return c
}

func row(tx, to, contract, kind, value string, ms int64) string {
	return fmt.Sprintf(`{"transaction_id":%q,"to":%q,"type":%q,"value":%q,"block_timestamp":%d,"token_info":{"address":%q}}`, tx, to, kind, value, ms, contract)
}

func TestValidAddress(t *testing.T) {
	require.True(t, ValidAddress(testAddress))
	payload, ok := decodeAddress(USDTContract)
	require.True(t, ok)
	require.Equal(t, usdtContractHex, hex.EncodeToString(payload))
	for _, bad := range []string{"", strings.ToLower(USDTContract), USDTContract[:33] + "u", USDTContract + "1", "0x" + usdtContractHex} {
		require.False(t, ValidAddress(bad), bad)
	}
}

func TestDepositsFiltersPagesAndSums(t *testing.T) {
	other := strings.Repeat("ab", 32)
	c := offline(func(r *http.Request) (int, string) {
		q := r.URL.Query()
		require.Equal(t, "api.trongrid.io", r.URL.Host)
		require.Equal(t, "test-key", r.Header.Get("TRON-PRO-API-KEY"))
		require.Equal(t, "true", q.Get("only_confirmed"))
		require.Equal(t, USDTContract, q.Get("contract_address"))
		require.Equal(t, "100000", q.Get("min_timestamp"))
		require.Equal(t, "200999", q.Get("max_timestamp"))
		if q.Get("fingerprint") == "" {
			return 200, `{"success":true,"data":[` + strings.Join([]string{
				row(testTx, testAddress, USDTContract, "Transfer", "10012345", 150999),
				row(other, testAddress, testAddress, "Transfer", "5", 150000),
				row(other, USDTContract, USDTContract, "Transfer", "5", 150000),
				row(other, testAddress, USDTContract, "Approval", "5", 150000),
				row(other, testAddress, USDTContract, "Transfer", "0", 150000),
				row(other, testAddress, USDTContract, "Transfer", "5", 201000),
			}, ",") + `],"meta":{"fingerprint":"next"}}`
		}
		return 200, `{"success":true,"data":[` + row(strings.ToUpper(testTx), testAddress, USDTContract, "Transfer", "7", 150999) + `],"meta":{}}`
	})
	got, err := c.Deposits(context.Background(), testAddress, 100, 200)
	require.NoError(t, err)
	require.Equal(t, []Deposit{{TxID: testTx, Address: testAddress, Micros: 10012352, Timestamp: 150}}, got)
}

func TestDepositsNeverReturnsPartialHistory(t *testing.T) {
	for name, second := range map[string]struct {
		code int
		body string
	}{
		"rate limited": {429, `{}`},
		"no success":   {200, `{"data":[]}`},
		"no data":      {200, `{"success":true}`},
		"bad json":     {200, `<html>`},
		"bad amount":   {200, `{"success":true,"data":[` + row(testTx, testAddress, USDTContract, "Transfer", "1e6", 150000) + `]}`},
		"stuck cursor": {200, `{"success":true,"data":[],"meta":{"fingerprint":"next"}}`},
	} {
		t.Run(name, func(t *testing.T) {
			c := offline(func(r *http.Request) (int, string) {
				if r.URL.Query().Get("fingerprint") == "" {
					return 200, `{"success":true,"data":[` + row(testTx, testAddress, USDTContract, "Transfer", "1", 150000) + `],"meta":{"fingerprint":"next"}}`
				}
				return second.code, second.body
			})
			got, err := c.Deposits(context.Background(), testAddress, 100, 200)
			require.Error(t, err)
			require.NotContains(t, err.Error(), "test-key")
			require.Nil(t, got)
		})
	}
}

func TestVerifyChecksSolidifiedLogs(t *testing.T) {
	log := func(contract, to, data string) string {
		return fmt.Sprintf(`{"address":%q,"topics":[%q,%q,%q],"data":%q}`, contract, transferTopic, strings.Repeat("0", 64), to, data)
	}
	self := strings.Repeat("0", 64)
	good := log(usdtContractHex, self, fmt.Sprintf("%064x", 10012345))
	for name, tc := range map[string]struct {
		id, result, logs string
		ms               int64
		ok               bool
	}{
		"valid":          {testTx, "SUCCESS", good, 150999, true},
		"not solidified": {"", "SUCCESS", good, 150999, false},
		"reverted":       {testTx, "REVERT", good, 150999, false},
		"other time":     {testTx, "SUCCESS", good, 160000, false},
		"fake token":     {testTx, "SUCCESS", log(strings.Repeat("a", 40), self, fmt.Sprintf("%064x", 10012345)), 150999, false},
		"other receiver": {testTx, "SUCCESS", log(usdtContractHex, strings.Repeat("1", 64), fmt.Sprintf("%064x", 10012345)), 150999, false},
		"other amount":   {testTx, "SUCCESS", good + "," + good, 150999, false},
	} {
		t.Run(name, func(t *testing.T) {
			c := offline(func(r *http.Request) (int, string) {
				require.Equal(t, "/walletsolidity/gettransactioninfobyid", r.URL.Path)
				return 200, fmt.Sprintf(`{"id":%q,"blockTimeStamp":%d,"receipt":{"result":%q},"log":[%s]}`, tc.id, tc.ms, tc.result, tc.logs)
			})
			err := c.Verify(context.Background(), Deposit{TxID: testTx, Address: testAddress, Micros: 10012345, Timestamp: 150})
			require.Equal(t, tc.ok, err == nil, "%v", err)
		})
	}
}

func TestHealthyRequiresRecentBlock(t *testing.T) {
	for ms, ok := range map[int64]bool{990_000: true, 700_000: false, 0: false} {
		c := offline(func(*http.Request) (int, string) {
			return 200, fmt.Sprintf(`{"block_header":{"raw_data":{"timestamp":%d}}}`, ms)
		})
		require.Equal(t, ok, c.Healthy(context.Background()) == nil)
	}
}
