package service

import (
	"context"
	"database/sql"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/payment/gatewallet"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

// TRON zero-payload test vector, never a default receiving address.
const gateTestAddress = "T9yD14Nj9j7xAB4dbGeiX9h8unkKHxuWwb"

type gateTestWallet struct {
	address  string
	err      error
	deposits []gatewallet.Deposit
	scans    int
}

func (w *gateTestWallet) CheckDepositsEnabled(context.Context) error { return w.err }
func (w *gateTestWallet) Address(context.Context) (string, error)    { return w.address, w.err }
func (w *gateTestWallet) Deposits(context.Context, int64, int64) ([]gatewallet.Deposit, error) {
	w.scans++
	return append([]gatewallet.Deposit(nil), w.deposits...), w.err
}

func TestGateUSDTMicroPrecision(t *testing.T) {
	for raw, want := range map[string]int64{"1": 1_000_000, "0.000001": 1, "20.012345000": 20_012_345, "001.10": 1_100_000, "9223372036854.775807": math.MaxInt64} {
		got, ok := gateParseMicros(raw)
		require.True(t, ok, raw)
		require.Equal(t, want, got)
		roundTrip, ok := gateParseMicros(gateAmount(got))
		require.True(t, ok)
		require.Equal(t, want, roundTrip)
	}
	for _, raw := range []string{"", "0", "0.000000", "0.1234567", "1.0000001", "9223372036854.775808", "1e2", "NaN", "-1", "+1", "1.", " 1", "1.2.3", ".1"} {
		_, ok := gateParseMicros(raw)
		require.False(t, ok, raw)
	}
}

func TestGateUSDTConfigFailsClosed(t *testing.T) {
	for _, name := range []string{"ENABLED", "SCAN_ONLY", "ADDRESS", "API_KEY", "SECRET", "SECRET_FILE", "API_KEY_FILE", "MATCH_MODE"} {
		t.Setenv("GATE_USDT_"+name, "")
	}
	db := &sql.DB{}
	require.Nil(t, loadGateUSDT(db).wallet)
	t.Setenv("GATE_USDT_ENABLED", "true")
	t.Setenv("GATE_USDT_API_KEY", "test-key")
	t.Setenv("GATE_USDT_ADDRESS", gateTestAddress)
	require.Nil(t, loadGateUSDT(db).wallet)
	path := filepath.Join(t.TempDir(), "test-secret")
	require.NoError(t, os.WriteFile(path, []byte("test-value\n"), 0600))
	t.Setenv("GATE_USDT_SECRET_FILE", path)
	g := loadGateUSDT(db)
	require.True(t, g.accept)
	require.NotNil(t, g.wallet)
	require.Zero(t, g.tolerance)
	t.Setenv("GATE_USDT_MATCH_MODE", "bounded")
	t.Setenv("GATE_USDT_SCAN_ONLY", "true")
	g = loadGateUSDT(db)
	require.False(t, g.accept)
	require.NotNil(t, g.wallet)
	require.Equal(t, int64(100), g.tolerance)
	t.Setenv("GATE_USDT_SECRET", "conflicting-value")
	require.Nil(t, loadGateUSDT(db).wallet)
	t.Setenv("GATE_USDT_SECRET", "")
	t.Setenv("GATE_USDT_ADDRESS", "bogus")
	require.Nil(t, loadGateUSDT(db).wallet)
}

func TestGateUSDTLimits(t *testing.T) {
	s := &PaymentService{gateUSDT: &gateUSDTRuntime{db: &sql.DB{}, wallet: &gateTestWallet{}, accept: true}}
	cfg := &PaymentConfig{Enabled: true, MinAmount: 1.2, MaxAmount: 100, DailyLimit: 50.4}
	ok, minAmount, maxAmount := s.GateUSDTLimits(cfg)
	require.True(t, ok)
	require.Equal(t, int64(2), minAmount)
	require.Equal(t, int64(50), maxAmount)
	for _, c := range []*PaymentConfig{nil, {}, {Enabled: true, BalanceDisabled: true}, {Enabled: true, MinAmount: 10, MaxAmount: 1}, {Enabled: true, MaxAmount: math.NaN()}} {
		ok, _, _ := s.GateUSDTLimits(c)
		require.False(t, ok)
	}
	_, _, err := s.ListGateUSDTOrders(context.Background(), 0, 1, 20, "")
	require.Equal(t, "FORBIDDEN", infraerrors.Reason(err))
	_, err = s.CreateGateUSDTOrder(context.Background(), 1, 1)
	require.Equal(t, "GATE_USDT_DISABLED", infraerrors.Reason(err))
}
