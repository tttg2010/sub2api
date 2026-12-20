// Package gatewallet provides a read-only Gate v4 client for USDT/TRX deposits.
//
// The client deliberately has no configurable endpoint.  Requests are always
// sent to Gate's production API origin, and callers should use a transport
// mock in tests rather than changing the endpoint or credentials.
package gatewallet

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	origin       = "https://api.gateio.ws"
	currencyPath = "/api/v4/spot/currencies/USDT"
	addressPath  = "/api/v4/wallet/deposit_address"
	depositsPath = "/api/v4/wallet/deposits"

	maxBody             = 1 << 20
	pageSize            = 100
	maxPages            = 1000
	windowSeconds int64 = 30 * 24 * 60 * 60
)

const tronBase58Alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

// Client reads Gate's public USDT chain status, private deposit address and
// private deposit records.  The HTTP client and clock are kept on the value so
// package tests can provide an offline transport and deterministic signatures.
type Client struct {
	key, secret string
	http        *http.Client
	now         func() time.Time
}

// New creates a read-only Gate wallet client.  It never contacts Gate by
// itself; network access occurs only when one of the methods is called.
func New(key, secret string) *Client {
	return &Client{
		key:    key,
		secret: secret,
		now:    time.Now,
		http: &http.Client{
			Timeout: 10 * time.Second,
			// Credentials must not follow a redirect to another host.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// Deposit is a Gate USDT deposit record.  Amount is intentionally retained as
// Gate's decimal string; callers decide how (or whether) to parse it.
type Deposit struct {
	TxID, Address, Amount, Currency, Chain, Status string
	Timestamp                                      int64
}

// Creditable reports whether a deposit is a completed USDT deposit on TRX.
// Other Gate statuses (including DEP_CREDITED) remain visible but are not
// treated as credited by this adapter.
func (d Deposit) Creditable() bool {
	return d.Currency == "USDT" && d.Chain == "TRX" && d.Status == "DONE"
}

// ValidAddress strictly validates a TRON mainnet Base58Check address.
// TRON addresses are 34 Base58 characters decoding to 25 bytes: version 0x41,
// a 20-byte payload and a four-byte double-SHA256 checksum.
func ValidAddress(address string) bool {
	if len(address) != 34 || address[0] != 'T' {
		return false
	}
	decoded, ok := decodeBase58(address)
	if !ok || len(decoded) != 25 || decoded[0] != 0x41 {
		return false
	}
	first := sha256.Sum256(decoded[:21])
	second := sha256.Sum256(first[:])
	return subtle.ConstantTimeCompare(decoded[21:], second[:4]) == 1
}

func decodeBase58(value string) ([]byte, bool) {
	if value == "" {
		return nil, false
	}
	base := big.NewInt(58)
	number := new(big.Int)
	for i := 0; i < len(value); i++ {
		digit := strings.IndexByte(tronBase58Alphabet, value[i])
		if digit < 0 {
			return nil, false
		}
		number.Mul(number, base)
		number.Add(number, big.NewInt(int64(digit)))
	}
	decoded := number.Bytes()
	leadingZeroes := 0
	for leadingZeroes < len(value) && value[leadingZeroes] == tronBase58Alphabet[0] {
		leadingZeroes++
	}
	result := make([]byte, leadingZeroes+len(decoded))
	copy(result[leadingZeroes:], decoded)
	return result, true
}

func (c *Client) get(ctx context.Context, path string, query url.Values, result any) error {
	encodedQuery := query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+path, nil)
	if err != nil {
		return errors.New("gatewallet: 请求无效")
	}
	req.URL.RawQuery = encodedQuery

	switch path {
	case currencyPath:
		// The public status endpoint must not receive private credentials.
	case addressPath, depositsPath:
		if c.key == "" || c.secret == "" {
			return errors.New("gatewallet: 缺少凭据")
		}
		timestamp := strconv.FormatInt(c.now().Unix(), 10)
		emptyBodyHash := sha512.Sum512(nil)
		mac := hmac.New(sha512.New, []byte(c.secret))
		// Gate signs the exact encoded query string used on the request.
		_, _ = fmt.Fprintf(mac, "GET\n%s\n%s\n%x\n%s", path, encodedQuery, emptyBodyHash, timestamp)
		req.Header.Set("KEY", c.key)
		req.Header.Set("SIGN", hex.EncodeToString(mac.Sum(nil)))
		req.Header.Set("Timestamp", timestamp)
	default:
		return errors.New("gatewallet: 未知接口")
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("gatewallet: 请求失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("gatewallet: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("gatewallet: 读取响应失败")
	}
	if len(body) > maxBody {
		return errors.New("gatewallet: 响应过大")
	}
	if err := json.Unmarshal(body, result); err != nil {
		return errors.New("gatewallet: 响应格式无效")
	}
	return nil
}

// CheckDepositsEnabled requires exactly one explicitly enabled USDT/TRX chain.
func (c *Client) CheckDepositsEnabled(ctx context.Context) error {
	var reply struct {
		Currency        string `json:"currency"`
		DepositDisabled *bool  `json:"deposit_disabled"`
		Delisted        *bool  `json:"delisted"`
		Chains          []struct {
			Name            string `json:"name"`
			DepositDisabled *bool  `json:"deposit_disabled"`
		} `json:"chains"`
	}
	if err := c.get(ctx, currencyPath, nil, &reply); err != nil {
		return err
	}
	if reply.Currency != "USDT" || (reply.DepositDisabled != nil && *reply.DepositDisabled) || (reply.Delisted != nil && *reply.Delisted) {
		return errors.New("gatewallet: 未找到 USDT/TRX 充值链")
	}
	found := false
	for _, chain := range reply.Chains {
		if chain.Name != "TRX" {
			continue
		}
		if found || chain.DepositDisabled == nil || *chain.DepositDisabled {
			return errors.New("gatewallet: TRX 充值不可用或链信息不明确")
		}
		found = true
	}
	if !found {
		return errors.New("gatewallet: 未找到 USDT/TRX 充值链")
	}
	return nil
}

// Address returns the unique usable USDT/TRX address.  A top-level fallback
// address is deliberately ignored: only an explicit multi-chain TRX entry is
// accepted, and TRON mainnet Base58Check validation is mandatory.
func (c *Client) Address(ctx context.Context) (string, error) {
	var reply struct {
		Currency string         `json:"currency"`
		Chains   []addressEntry `json:"multichain_addresses"`
	}
	if err := c.get(ctx, addressPath, url.Values{"currency": {"USDT"}}, &reply); err != nil {
		return "", err
	}
	if reply.Currency != "USDT" {
		return "", errors.New("gatewallet: 未找到 USDT/TRX 多链地址")
	}
	var address string
	for _, item := range reply.Chains {
		if item.Chain != "TRX" {
			continue
		}
		if address != "" || !usableDepositAddress(item) {
			return "", errors.New("gatewallet: TRX 地址不可用或不唯一")
		}
		address = item.Address
	}
	if address == "" {
		return "", errors.New("gatewallet: 未找到 USDT/TRX 多链地址")
	}
	return address, nil
}

type addressEntry struct {
	Chain       string          `json:"chain"`
	Address     string          `json:"address"`
	Failed      json.RawMessage `json:"obtain_failed"`
	PaymentID   string          `json:"payment_id"`
	PaymentName string          `json:"payment_name"`
}

func usableDepositAddress(item addressEntry) bool {
	if item.Address == "" || item.PaymentID != "" || item.PaymentName != "" || !ValidAddress(item.Address) {
		return false
	}
	// Gate has returned this optional field both present and absent.  Absence
	// means no obtain failure; an explicit null or malformed value is rejected.
	if len(item.Failed) == 0 {
		return true
	}
	if string(item.Failed) == "null" {
		return false
	}
	var failed int
	if err := json.Unmarshal(item.Failed, &failed); err != nil || failed != 0 {
		return false
	}
	return true
}

type record struct {
	ID        string          `json:"id"`
	TxID      string          `json:"txid"`
	Address   string          `json:"address"`
	Amount    string          `json:"amount"`
	Currency  string          `json:"currency"`
	Chain     string          `json:"chain"`
	Status    string          `json:"status"`
	Timestamp json.RawMessage `json:"timestamp"`
}

// Deposits reads the closed Unix-second interval [from,to].  Intervals over 30
// days are split, and a failed page causes the whole call to fail with no
// partial records returned.
func (c *Client) Deposits(ctx context.Context, from, to int64) ([]Deposit, error) {
	if from < 0 || to < from {
		return nil, errors.New("gatewallet: 时间范围无效")
	}

	var deposits []Deposit
	pages := 0
	for start := from; ; {
		end := to
		if to-start >= windowSeconds {
			end = start + windowSeconds - 1
		}
		query := url.Values{
			"currency": {"USDT"},
			"from":     {strconv.FormatInt(start, 10)},
			"limit":    {strconv.Itoa(pageSize)},
			"to":       {strconv.FormatInt(end, 10)},
		}
		var previous []record
		for offset := 0; ; offset += pageSize {
			if pages >= maxPages {
				return nil, errors.New("gatewallet: 查询页数超限，请缩小时间范围")
			}
			pages++
			query.Set("offset", strconv.Itoa(offset))
			var page []record
			if err := c.get(ctx, depositsPath, query, &page); err != nil {
				return nil, err
			}
			if page == nil || len(page) > pageSize {
				return nil, errors.New("gatewallet: 无效的充值记录页")
			}
			if len(page) == pageSize && recordsEqual(previous, page) {
				return nil, errors.New("gatewallet: 充值分页未前进")
			}
			for _, item := range page {
				if item.Currency != "USDT" || item.Chain != "TRX" {
					continue
				}
				timestamp, err := parseTimestamp(item.Timestamp)
				if err != nil || timestamp < 0 {
					return nil, errors.New("gatewallet: 充值时间无效")
				}
				if timestamp < start || timestamp > end {
					continue
				}
				deposits = append(deposits, Deposit{
					TxID:      item.TxID,
					Address:   item.Address,
					Amount:    item.Amount,
					Currency:  item.Currency,
					Chain:     item.Chain,
					Status:    item.Status,
					Timestamp: timestamp,
				})
			}
			if len(page) < pageSize {
				break
			}
			previous = page
		}
		if end == to {
			return deposits, nil
		}
		start = end + 1
	}
}

func recordsEqual(a, b []record) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].TxID != b[i].TxID || a[i].Address != b[i].Address || a[i].Amount != b[i].Amount ||
			a[i].Currency != b[i].Currency || a[i].Chain != b[i].Chain || a[i].Status != b[i].Status ||
			string(a[i].Timestamp) != string(b[i].Timestamp) {
			return false
		}
	}
	return true
}

func parseTimestamp(raw json.RawMessage) (int64, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, errors.New("missing timestamp")
	}
	if raw[0] == '"' {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil || value == "" {
			return 0, errors.New("invalid timestamp")
		}
		return strconv.ParseInt(value, 10, 64)
	}
	// Gate's numeric timestamp form is a JSON integer.  Unmarshalling directly
	// into int64 rejects fractions and scientific notation without float loss.
	var value int64
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0, errors.New("invalid timestamp")
	}
	return value, nil
}
