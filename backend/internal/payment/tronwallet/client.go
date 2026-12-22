// Package tronwallet reads confirmed USDT (TRC20) transfers to one TRON
// address through TronGrid. It holds no private key and cannot move funds.
//
// The origin and token contract are deliberately not configurable: tests use a
// transport mock, and a look-alike token must never be accepted by mistake.
package tronwallet

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	origin = "https://api.trongrid.io"

	// USDTContract is Tether's official TRC20 contract on TRON mainnet.
	USDTContract    = "TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t"
	usdtContractHex = "a614f803b6fd780986a42c78ec9c7f77e6ded13c"
	transferTopic   = "ddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"

	maxBody     = 2 << 20
	pageSize    = 200
	maxPages    = 500
	maxBlockAge = 3 * time.Minute

	tronBase58Alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
)

// Client is a read-only TronGrid client. The HTTP client and clock live on the
// value so tests can run offline.
type Client struct {
	key  string
	http *http.Client
	now  func() time.Time
}

// New creates a client. An empty key uses TronGrid's rate-limited public tier.
func New(key string) *Client {
	return &Client{
		key: key,
		now: time.Now,
		http: &http.Client{
			Timeout: 10 * time.Second,
			// The API key must not follow a redirect to another host.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// Deposit is the total USDT one transaction moved to the queried address.
type Deposit struct {
	TxID, Address string
	Micros        int64 // 1 USDT = 1,000,000
	Timestamp     int64 // block time, Unix seconds
}

// ValidAddress strictly validates a TRON mainnet Base58Check address.
func ValidAddress(address string) bool {
	_, ok := decodeAddress(address)
	return ok
}

// decodeAddress returns the 20-byte account payload used in event topics.
func decodeAddress(address string) ([]byte, bool) {
	if len(address) != 34 || address[0] != 'T' {
		return nil, false
	}
	number := new(big.Int)
	for i := 0; i < len(address); i++ {
		digit := strings.IndexByte(tronBase58Alphabet, address[i])
		if digit < 0 {
			return nil, false
		}
		number.Mul(number, big.NewInt(58))
		number.Add(number, big.NewInt(int64(digit)))
	}
	decoded := number.Bytes()
	if len(decoded) != 25 || decoded[0] != 0x41 {
		return nil, false
	}
	first := sha256.Sum256(decoded[:21])
	second := sha256.Sum256(first[:])
	if subtle.ConstantTimeCompare(decoded[21:], second[:4]) != 1 {
		return nil, false
	}
	return decoded[1:21], true
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body []byte, result any) error {
	req, err := http.NewRequestWithContext(ctx, method, origin+path, bytes.NewReader(body))
	if err != nil {
		return errors.New("tronwallet: invalid request")
	}
	req.URL.RawQuery = query.Encode()
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.key != "" {
		req.Header.Set("TRON-PRO-API-KEY", c.key)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("tronwallet: request failed")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("tronwallet: HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("tronwallet: reading response failed")
	}
	if len(raw) > maxBody {
		return errors.New("tronwallet: response too large")
	}
	if err := json.Unmarshal(raw, result); err != nil {
		return errors.New("tronwallet: malformed response")
	}
	return nil
}

// Healthy requires a recent solidified block, so no order is quoted while the
// node is stalled and payments could not be seen.
func (c *Client) Healthy(ctx context.Context) error {
	var reply struct {
		Header struct {
			Raw struct {
				Timestamp int64 `json:"timestamp"`
			} `json:"raw_data"`
		} `json:"block_header"`
	}
	if err := c.do(ctx, http.MethodPost, "/walletsolidity/getblock", nil, []byte(`{"detail":false}`), &reply); err != nil {
		return err
	}
	age := c.now().Sub(time.UnixMilli(reply.Header.Raw.Timestamp))
	if age > maxBlockAge || age < -maxBlockAge {
		return errors.New("tronwallet: solidified block is stale")
	}
	return nil
}

type transferPage struct {
	Success bool `json:"success"`
	Data    *[]struct {
		TxID  string `json:"transaction_id"`
		To    string `json:"to"`
		Type  string `json:"type"`
		Value string `json:"value"`
		Time  int64  `json:"block_timestamp"`
		Token struct {
			Address string `json:"address"`
		} `json:"token_info"`
	} `json:"data"`
	Meta struct {
		Fingerprint string `json:"fingerprint"`
	} `json:"meta"`
}

// Deposits returns confirmed USDT transfers to address in the closed
// Unix-second interval [from,to], oldest first. Any failed page fails the whole
// call. Several transfers in one transaction are summed because a TxID can only
// be claimed once.
func (c *Client) Deposits(ctx context.Context, address string, from, to int64) ([]Deposit, error) {
	if !ValidAddress(address) || from < 0 || to < from {
		return nil, errors.New("tronwallet: invalid query")
	}
	query := url.Values{
		"only_confirmed":   {"true"},
		"only_to":          {"true"},
		"contract_address": {USDTContract},
		"order_by":         {"block_timestamp,asc"},
		"min_timestamp":    {strconv.FormatInt(from*1000, 10)},
		"max_timestamp":    {strconv.FormatInt(to*1000+999, 10)},
		"limit":            {strconv.Itoa(pageSize)},
	}
	var deposits []Deposit
	index := map[string]int{}
	seen := map[string]bool{}
	for range maxPages {
		var page transferPage
		if err := c.do(ctx, http.MethodGet, "/v1/accounts/"+address+"/transactions/trc20", query, nil, &page); err != nil {
			return nil, err
		}
		if !page.Success || page.Data == nil {
			return nil, errors.New("tronwallet: invalid transfer page")
		}
		for _, item := range *page.Data {
			// Approvals share this feed; other tokens and recipients must not pass
			// even if the server ignores a filter.
			if item.Type != "Transfer" || item.To != address || item.Token.Address != USDTContract {
				continue
			}
			at := item.Time / 1000
			micros, err := strconv.ParseInt(item.Value, 10, 64)
			if err != nil || micros < 0 || !validTxID(item.TxID) {
				return nil, errors.New("tronwallet: invalid transfer record")
			}
			if micros == 0 || at < from || at > to { // zero-value address poisoning
				continue
			}
			txID := strings.ToLower(item.TxID)
			if i, ok := index[txID]; ok {
				if deposits[i].Micros > math.MaxInt64-micros {
					return nil, errors.New("tronwallet: transfer overflow")
				}
				deposits[i].Micros += micros
				continue
			}
			index[txID] = len(deposits)
			deposits = append(deposits, Deposit{TxID: txID, Address: address, Micros: micros, Timestamp: at})
		}
		next := page.Meta.Fingerprint
		if next == "" {
			return deposits, nil
		}
		if seen[next] {
			return nil, errors.New("tronwallet: pagination did not advance")
		}
		seen[next] = true
		query.Set("fingerprint", next)
	}
	return nil, errors.New("tronwallet: too many pages")
}

func validTxID(txID string) bool {
	_, err := hex.DecodeString(txID)
	return err == nil && len(txID) == 64
}

// Verify re-reads the transaction from the solidified (irreversible) state and
// checks the USDT event logs, so an indexer error alone can never credit money.
func (c *Client) Verify(ctx context.Context, d Deposit) error {
	account, ok := decodeAddress(d.Address)
	if !ok || !validTxID(d.TxID) || d.Micros <= 0 {
		return errors.New("tronwallet: invalid deposit")
	}
	body, err := json.Marshal(map[string]string{"value": d.TxID})
	if err != nil {
		return err
	}
	var info struct {
		ID      string `json:"id"`
		Time    int64  `json:"blockTimeStamp"`
		Receipt struct {
			Result string `json:"result"`
		} `json:"receipt"`
		Log []struct {
			Address string   `json:"address"`
			Topics  []string `json:"topics"`
			Data    string   `json:"data"`
		} `json:"log"`
	}
	if err := c.do(ctx, http.MethodPost, "/walletsolidity/gettransactioninfobyid", nil, body, &info); err != nil {
		return err
	}
	if !strings.EqualFold(info.ID, d.TxID) {
		return errors.New("tronwallet: transaction is not solidified")
	}
	if info.Receipt.Result != "SUCCESS" || info.Time/1000 != d.Timestamp {
		return errors.New("tronwallet: transaction does not match")
	}
	recipient := strings.Repeat("0", 24) + hex.EncodeToString(account)
	total := new(big.Int)
	for _, entry := range info.Log {
		if !strings.EqualFold(entry.Address, usdtContractHex) || len(entry.Topics) != 3 ||
			!strings.EqualFold(entry.Topics[0], transferTopic) || !strings.EqualFold(entry.Topics[2], recipient) {
			continue
		}
		value, ok := new(big.Int).SetString(entry.Data, 16)
		if !ok || value.Sign() < 0 {
			return errors.New("tronwallet: invalid transfer log")
		}
		total.Add(total, value)
	}
	if total.Cmp(big.NewInt(d.Micros)) != 0 {
		return errors.New("tronwallet: transferred amount does not match")
	}
	return nil
}
