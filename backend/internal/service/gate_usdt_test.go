package service

import (
	"context"
	"database/sql"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/payment/tronwallet"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

// TRON zero-payload test vector, never a default receiving address.
const gateTestAddress = "T9yD14Nj9j7xAB4dbGeiX9h8unkKHxuWwb"

type gateTestWallet struct {
	err       error
	verifyErr error
	deposits  []tronwallet.Deposit
	scans     int
	verified  int
}

func (w *gateTestWallet) Healthy(context.Context) error { return w.err }
func (w *gateTestWallet) Verify(context.Context, tronwallet.Deposit) error {
	w.verified++
	return w.verifyErr
}
func (w *gateTestWallet) Deposits(context.Context, string, int64, int64) ([]tronwallet.Deposit, error) {
	w.scans++
	return append([]tronwallet.Deposit(nil), w.deposits...), w.err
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
	for _, name := range []string{"USDT_TRC20_ENABLED", "USDT_TRC20_SCAN_ONLY", "USDT_TRC20_ADDRESS", "USDT_TRC20_MATCH_MODE", "USDT_TRC20_MIN_USD", "TRONGRID_API_KEY", "TRONGRID_API_KEY_FILE"} {
		t.Setenv(name, "")
	}
	db := &sql.DB{}
	t.Setenv("USDT_TRC20_ADDRESS", gateTestAddress)
	require.Nil(t, loadGateUSDT(db).wallet)
	// Switches left over from the Gate integration must not enable anything.
	t.Setenv("GATE_USDT_ENABLED", "true")
	require.Nil(t, loadGateUSDT(db).wallet)
	t.Setenv("USDT_TRC20_ENABLED", "true")
	g := loadGateUSDT(db)
	require.True(t, g.accept)
	require.NotNil(t, g.wallet)
	require.Zero(t, g.tolerance)
	for _, bad := range []string{"0", "-1", "1.5", "ten", "100001"} {
		t.Setenv("USDT_TRC20_MIN_USD", bad)
		require.Nil(t, loadGateUSDT(db).wallet, bad)
	}
	t.Setenv("USDT_TRC20_MIN_USD", "10")
	require.Equal(t, int64(10), loadGateUSDT(db).minUSD)
	path := filepath.Join(t.TempDir(), "key")
	t.Setenv("TRONGRID_API_KEY_FILE", path)
	require.Nil(t, loadGateUSDT(db).wallet, "missing file")
	require.NoError(t, os.WriteFile(path, []byte("\n"), 0600))
	require.Nil(t, loadGateUSDT(db).wallet, "empty file")
	require.NoError(t, os.WriteFile(path, []byte("test-value\n"), 0600))
	t.Setenv("USDT_TRC20_MATCH_MODE", "bounded")
	t.Setenv("USDT_TRC20_SCAN_ONLY", "true")
	g = loadGateUSDT(db)
	require.False(t, g.accept)
	require.NotNil(t, g.wallet)
	require.Equal(t, int64(100), g.tolerance)
	t.Setenv("TRONGRID_API_KEY", "conflicting-value")
	require.Nil(t, loadGateUSDT(db).wallet)
	t.Setenv("TRONGRID_API_KEY", "")
	t.Setenv("USDT_TRC20_ADDRESS", "bogus")
	require.Nil(t, loadGateUSDT(db).wallet)
}

func TestGateUSDTLimits(t *testing.T) {
	s := &PaymentService{gateUSDT: &gateUSDTRuntime{db: &sql.DB{}, wallet: &gateTestWallet{}, accept: true}}
	cfg := &PaymentConfig{Enabled: true, MinAmount: 1.2, MaxAmount: 100, DailyLimit: 50.4}
	ok, minAmount, maxAmount := s.GateUSDTLimits(cfg)
	require.True(t, ok)
	require.Equal(t, int64(2), minAmount)
	require.Equal(t, int64(50), maxAmount)
	// The USDT minimum applies in place of the shared one, in both directions.
	for _, shared := range []float64{100, 1} {
		s.gateUSDT.minUSD = 10
		ok, minAmount, _ = s.GateUSDTLimits(&PaymentConfig{Enabled: true, MinAmount: shared})
		require.True(t, ok)
		require.Equal(t, int64(10), minAmount)
	}
	s.gateUSDT.minUSD = 0
	for _, c := range []*PaymentConfig{nil, {}, {Enabled: true, BalanceDisabled: true}, {Enabled: true, MinAmount: 10, MaxAmount: 1}, {Enabled: true, MaxAmount: math.NaN()}} {
		ok, _, _ := s.GateUSDTLimits(c)
		require.False(t, ok)
	}
	_, _, err := s.ListGateUSDTOrders(context.Background(), 0, 1, 20, "")
	require.Equal(t, "FORBIDDEN", infraerrors.Reason(err))
	_, err = s.CreateGateUSDTOrder(context.Background(), 1, 1)
	require.Equal(t, "GATE_USDT_DISABLED", infraerrors.Reason(err))
}
