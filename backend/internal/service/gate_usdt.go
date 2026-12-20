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

	"github.com/Wei-Shaw/sub2api/internal/payment/gatewallet"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	gateMicros     int64 = 1_000_000
	gateTailMax    int64 = 99_999
	gateTolerance  int64 = 100
	gateMaxUSD     int64 = 100_000
	gateOrderLimit       = 12
)

// No payment.Provider here: neither notifications nor gateway refunds are
// valid for account deposits. Only this read-only client sees the credentials.
type gateDepositReader interface {
	CheckDepositsEnabled(context.Context) error
	Address(context.Context) (string, error)
	Deposits(context.Context, int64, int64) ([]gatewallet.Deposit, error)
}

type gateUSDTRuntime struct {
	db        *sql.DB
	wallet    gateDepositReader
	address   string
	tolerance int64
	accept    bool
}

func gateCredential(name string) string {
	value := strings.TrimSpace(os.Getenv(name))
	if path := strings.TrimSpace(os.Getenv(name + "_FILE")); path != "" {
		if value != "" { // Ambiguous rotation: fail closed.
			return ""
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return ""
		}
		value = strings.TrimSpace(string(b))
	}
	if len(value) > 512 || strings.ContainsAny(value, " \t\r\n") {
		return ""
	}
	return value
}

// Keep credentials out of the generic payment provider JSON and admin APIs.
// Disabled installations still have access to historical orders.
func loadGateUSDT(db *sql.DB) *gateUSDTRuntime {
	g := &gateUSDTRuntime{db: db}
	enabled := os.Getenv("GATE_USDT_ENABLED") == "true"
	scanOnly := os.Getenv("GATE_USDT_SCAN_ONLY") == "true"
	if !enabled && !scanOnly {
		return g
	}
	address := strings.TrimSpace(os.Getenv("GATE_USDT_ADDRESS"))
	key, secret := gateCredential("GATE_USDT_API_KEY"), gateCredential("GATE_USDT_SECRET")
	if db == nil || !gatewallet.ValidAddress(address) || key == "" || secret == "" {
		slog.Error("Gate USDT disabled: missing credentials or invalid dedicated TRON address")
		return g
	}
	g.address, g.wallet = address, gatewallet.New(key, secret)
	g.accept = enabled && !scanOnly
	if os.Getenv("GATE_USDT_MATCH_MODE") == "bounded" {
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
	minAmount = math.Max(minAmount, math.Ceil(cfg.MinAmount))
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
