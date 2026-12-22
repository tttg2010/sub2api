package service

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/payment/tronwallet"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	gateMicros     int64 = 1_000_000
	gateTailMax    int64 = 99_999
	gateTolerance  int64 = 100
	gateMaxUSD     int64 = 100_000
	gateOrderLimit       = 12
)

// USDT is received by a self-custody TRON wallet (imToken) and matched against
// confirmed on-chain transfers. The "gate" names and gate_usdt_* tables predate
// that and are kept because the tables already exist in production.
//
// No payment.Provider here: neither notifications nor gateway refunds apply.
type gateDepositReader interface {
	Healthy(context.Context) error
	Deposits(ctx context.Context, address string, from, to int64) ([]tronwallet.Deposit, error)
	Verify(context.Context, tronwallet.Deposit) error
}

type gateUSDTRuntime struct {
	db        *sql.DB
	wallet    gateDepositReader
	address   string
	tolerance int64
	accept    bool
	minUSD    int64 // replaces the shared minimum recharge when positive
}

// gateCredential returns false when the value is misconfigured. An absent value
// is valid: TronGrid also serves unauthenticated, rate-limited requests.
func gateCredential(name string) (string, bool) {
	value := strings.TrimSpace(os.Getenv(name))
	if path := strings.TrimSpace(os.Getenv(name + "_FILE")); path != "" {
		if value != "" { // Ambiguous rotation: fail closed.
			return "", false
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return "", false
		}
		if value = strings.TrimSpace(string(b)); value == "" {
			return "", false
		}
	}
	if len(value) > 512 || strings.ContainsAny(value, " \t\r\n") {
		return "", false
	}
	return value, true
}

// Keep credentials out of the generic payment provider JSON and admin APIs.
// Disabled installations still have access to historical orders.
func loadGateUSDT(db *sql.DB) *gateUSDTRuntime {
	g := &gateUSDTRuntime{db: db}
	enabled := os.Getenv("USDT_TRC20_ENABLED") == "true"
	scanOnly := os.Getenv("USDT_TRC20_SCAN_ONLY") == "true"
	if !enabled && !scanOnly {
		return g
	}
	address := strings.TrimSpace(os.Getenv("USDT_TRC20_ADDRESS"))
	key, ok := gateCredential("TRONGRID_API_KEY")
	if db == nil || !ok || !tronwallet.ValidAddress(address) {
		slog.Error("USDT disabled: invalid TRON address or unreadable TronGrid API key")
		return g
	}
	if raw := strings.TrimSpace(os.Getenv("USDT_TRC20_MIN_USD")); raw != "" {
		minUSD, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || minUSD < 1 || minUSD > gateMaxUSD {
			slog.Error("USDT disabled: USDT_TRC20_MIN_USD must be a whole number of USD")
			return g
		}
		g.minUSD = minUSD
	}
	if key == "" {
		slog.Warn("USDT is using TronGrid without an API key; requests may be rate limited")
	}
	g.address, g.wallet = address, tronwallet.New(key)
	g.accept = enabled && !scanOnly
	if os.Getenv("USDT_TRC20_MATCH_MODE") == "bounded" {
		g.tolerance = gateTolerance
	}
	return g
}

func (s *PaymentService) GateUSDTLimits(cfg *PaymentConfig) (bool, int64, int64) {
	if s == nil || s.gateUSDT == nil || s.gateUSDT.db == nil || !s.gateUSDT.accept || s.gateUSDT.wallet == nil ||
		cfg == nil || !cfg.Enabled || cfg.BalanceDisabled {
		return false, 0, 0
	}
	minAmount, maxAmount := 1.0, float64(gateMaxUSD)
	for _, v := range []float64{cfg.MinAmount, cfg.MaxAmount, cfg.DailyLimit} {
		if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return false, 0, 0
		}
	}
	if s.gateUSDT.minUSD > 0 {
		minAmount = float64(s.gateUSDT.minUSD)
	} else {
		minAmount = math.Max(minAmount, math.Ceil(cfg.MinAmount))
	}
	for _, limit := range []float64{cfg.MaxAmount, cfg.DailyLimit} {
		if limit > 0 {
			maxAmount = math.Min(maxAmount, math.Floor(limit))
		}
	}
	if minAmount > maxAmount {
		return false, 0, 0
	}
	return true, int64(minAmount), int64(maxAmount)
}

func gateUnavailable() error {
	return infraerrors.ServiceUnavailable("GATE_USDT_UNAVAILABLE", "USDT deposits are temporarily unavailable")
}

func gateAmount(micros int64) string {
	return fmt.Sprintf("%d.%06d", micros/gateMicros, micros%gateMicros)
}

// Reject rather than round precision beyond a micro-USDT. In particular
// strconv.ParseFloat would accept exponents, signs and non-finite amounts.
func gateParseMicros(raw string) (int64, bool) {
	whole, fraction, dot := strings.Cut(raw, ".")
	if whole == "" || (dot && fraction == "") || len(raw) > 64 {
		return 0, false
	}
	for _, part := range []string{whole, fraction} {
		for i := range part {
			if part[i] < '0' || part[i] > '9' {
				return 0, false
			}
		}
	}
	fraction = strings.TrimRight(fraction, "0")
	if len(fraction) > 6 {
		return 0, false
	}
	micros, err := strconv.ParseInt(whole+fraction+strings.Repeat("0", 6-len(fraction)), 10, 64)
	return micros, err == nil && micros > 0
}
