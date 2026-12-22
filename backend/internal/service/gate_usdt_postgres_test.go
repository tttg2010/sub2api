package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/payment/tronwallet"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/migrations"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// Explicit opt-in. Never use a configured server, developer DB or a real
// wallet: the temporary cluster has a private Unix socket and no TCP listener.
func gatePostgres(t *testing.T) *sql.DB {
	t.Helper()
	if os.Getenv("GATE_USDT_TEST_POSTGRES") != "1" {
		t.Skip("set GATE_USDT_TEST_POSTGRES=1 with initdb and pg_ctl on PATH")
	}
	root := t.TempDir()
	data := filepath.Join(root, "data")
	cmd := func(exe string, args ...string) {
		t.Helper()
		c := exec.Command(exe, args...)
		c.Dir = root
		c.Env = []string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C"}
		out, err := c.CombinedOutput()
		require.NoError(t, err, "%s: %s", exe, out)
	}
	cmd("initdb", "-D", data, "-U", "gate_qa", "--no-sync", "--encoding=UTF8", "--auth-local=trust", "--auth-host=reject")
	cmd("pg_ctl", "-D", data, "-o", "-F -k . -h ''", "-l", filepath.Join(root, "postgres.log"), "-w", "start")
	t.Cleanup(func() { cmd("pg_ctl", "-D", data, "-m", "immediate", "-w", "stop") })
	db, err := sql.Open("postgres", fmt.Sprintf("host='%s' port=5432 user=gate_qa dbname=postgres sslmode=disable connect_timeout=5", data))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, db.Ping())
	for _, migration := range []string{"001_init.sql", "004_add_redeem_code_notes.sql", "093_payment_audit_logs.sql", "102_add_balance_notify_threshold_type.sql", "255_gate_usdt.sql", "255_gate_usdt.sql", "257_usdt_manual_settlement.sql", "257_usdt_manual_settlement.sql"} {
		body, err := migrations.FS.ReadFile(migration)
		require.NoError(t, err)
		_, err = db.Exec(string(body))
		require.NoError(t, err, migration)
	}
	return db
}

func TestGateUSDTPostgres(t *testing.T) {
	db := gatePostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	execSQL := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	var nextID int64
	user := func() int64 {
		nextID++
		execSQL(`INSERT INTO users(id,email,password_hash,balance) VALUES($1,$2,'fixture',0.5)`, nextID, fmt.Sprintf("u%d@example.invalid", nextID))
		return nextID
	}
	settings := &paymentConfigSettingRepoStub{values: map[string]string{
		SettingPaymentEnabled: "true", SettingBalanceRechargeMult: "6.7", SettingRechargeFeeRate: "4", SettingRechargeBonusTiers: `[{"min_amount":1,"bonus_percent":100}]`,
	}}
	w := &gateTestWallet{}
	g := &gateUSDTRuntime{db: db, wallet: w, address: gateTestAddress, accept: true}
	s := &PaymentService{gateUSDT: g, configService: NewPaymentConfigService(nil, settings, nil)}
	create := func(uid, usd int64) *GateUSDTOrder {
		t.Helper()
		o, err := s.CreateGateUSDTOrder(ctx, uid, usd)
		require.NoError(t, err)
		require.Equal(t, "PENDING", o.Status)
		require.Equal(t, usd, o.Amount)
		require.Equal(t, gateTestAddress, o.Address)
		require.Equal(t, 15*time.Minute, o.ExpiresAt.Sub(o.CreatedAt))
		require.Regexp(t, `^gu_[0-9a-f]{32}$`, o.TradeNo)
		require.Regexp(t, `^\d+\.\d{6}$`, o.PayAmount)
		micros, valid := gateParseMicros(o.PayAmount)
		require.True(t, valid)
		require.Greater(t, micros, usd*gateMicros)
		require.LessOrEqual(t, micros, usd*gateMicros+gateTailMax)
		return o
	}
	var seq int
	deposit := func(o *GateUSDTOrder, delta int64) tronwallet.Deposit {
		seq++
		micros, _ := gateParseMicros(o.PayAmount)
		return tronwallet.Deposit{TxID: fmt.Sprintf("ab%062x", seq), Address: gateTestAddress, Micros: micros + delta, Timestamp: o.CreatedAt.Unix()}
	}
	assertCredit := func(uid, usd int64) {
		t.Helper()
		var balance, total float64
		var n, audits int
		err := db.QueryRowContext(ctx, `SELECT balance,total_recharged,
			(SELECT count(*) FROM redeem_codes WHERE status='used' AND used_by=$1 AND type='balance' AND notes LIKE 'USDT/TRC20 %'),
			(SELECT count(*) FROM gate_usdt_orders o JOIN payment_audit_logs a ON a.order_id=o.trade_no WHERE o.user_id=$1 AND a.action='GATE_USDT_CREDITED')
			FROM users WHERE id=$1`, uid).Scan(&balance, &total, &n, &audits)
		require.NoError(t, err)
		require.Equal(t, 0.5+float64(usd), balance)
		require.Equal(t, float64(usd), total)
		want := 0
		if usd > 0 {
			want = 1
		}
		require.Equal(t, want, n)
		require.Equal(t, want, audits)
	}
	uid := user()
	_, err := s.CreateGateUSDTOrder(ctx, uid, 10)
	require.Equal(t, "GATE_USDT_UNAVAILABLE", infraerrors.Reason(err))
	require.NoError(t, s.reconcileGateUSDT(ctx))
	t.Run("preflight", func(t *testing.T) {
		for _, v := range []int64{0, -1, 100001} {
			_, err := s.CreateGateUSDTOrder(ctx, uid, v)
			require.Equal(t, "INVALID_AMOUNT", infraerrors.Reason(err))
		}
		w.err = errors.New("stale block")
		_, err := s.CreateGateUSDTOrder(ctx, uid, 10)
		require.Equal(t, "GATE_USDT_UNAVAILABLE", infraerrors.Reason(err))
		w.err = nil
		settings.values[SettingBalancePayDisabled] = "true"
		_, err = s.CreateGateUSDTOrder(ctx, uid, 10)
		require.Equal(t, "GATE_USDT_DISABLED", infraerrors.Reason(err))
		delete(settings.values, SettingBalancePayDisabled)
	})
	t.Run("concurrent create, scoped reads, and duplicate credit", func(t *testing.T) {
		var wg sync.WaitGroup
		orders := make([]*GateUSDTOrder, 8)
		errs := make([]error, len(orders))
		for i := range orders {
			wg.Go(func() { orders[i], errs[i] = s.CreateGateUSDTOrder(ctx, uid, 67) })
		}
		wg.Wait()
		for _, err := range errs {
			require.NoError(t, err)
		}
		o := create(uid, 67)
		for _, got := range orders {
			require.Equal(t, o.TradeNo, got.TradeNo)
		}
		_, err := s.CreateGateUSDTOrder(ctx, uid, 68)
		require.Equal(t, "GATE_USDT_PENDING", infraerrors.Reason(err))
		other := user()
		_, err = s.GetGateUSDTOrder(ctx, other, o.TradeNo)
		require.Equal(t, "NOT_FOUND", infraerrors.Reason(err))
		_, n, err := s.ListGateUSDTOrders(ctx, other, 1, 20, "")
		require.NoError(t, err)
		require.Zero(t, n)
		items, n, err := s.ListGateUSDTOrders(ctx, uid, 1, 20, "PENDING")
		require.NoError(t, err)
		require.Equal(t, int64(1), n)
		require.Empty(t, items[0].Address)
		g.accept = false
		hidden, err := s.GetGateUSDTOrder(ctx, uid, o.TradeNo)
		require.NoError(t, err)
		require.Empty(t, hidden.Address)
		g.accept = true
		d := deposit(o, 0)
		for i := range errs {
			wg.Go(func() {
				dup := d
				if i%2 == 1 {
					dup.TxID = strings.ToUpper(d.TxID)
				}
				_, errs[i] = g.recordDeposit(ctx, dup)
			})
		}
		wg.Wait()
		for _, err := range errs {
			require.NoError(t, err)
		}
		w.deposits = []tronwallet.Deposit{d, deposit(o, 0)}
		require.NoError(t, s.reconcileGateUSDT(ctx))
		got, err := s.GetGateUSDTOrder(ctx, uid, o.TradeNo)
		require.NoError(t, err)
		require.Equal(t, "COMPLETED", got.Status)
		require.Empty(t, got.Address)
		require.Equal(t, o.PayAmount, got.PaidAmount)
		require.Equal(t, d.TxID, got.TxID)
		assertCredit(uid, 67)
		o2 := create(other, 5)
		d.Micros, _ = gateParseMicros(o2.PayAmount)
		d.Timestamp = o2.CreatedAt.Unix()
		_, err = g.recordDeposit(ctx, d)
		require.NoError(t, err)
		assertCredit(other, 0)
	})
	t.Run("only valid transfers", func(t *testing.T) {
		id := user()
		o := create(id, 11)
		for _, mutate := range []func(*tronwallet.Deposit){
			func(d *tronwallet.Deposit) { d.Address = strings.ToLower(d.Address) }, func(d *tronwallet.Deposit) { d.Micros = 0 },
			func(d *tronwallet.Deposit) { d.TxID = strings.Repeat("Z", 64) }, func(d *tronwallet.Deposit) { d.Timestamp-- },
			func(d *tronwallet.Deposit) { d.Micros++ },
		} {
			d := deposit(o, 0)
			mutate(&d)
			_, err := g.recordDeposit(ctx, d)
			require.NoError(t, err)
		}
		assertCredit(id, 0)
	})
	for i, tc := range []struct {
		mode, delta int64
		want        bool
	}{{0, 1, false}, {100, -1, false}, {100, 101, false}, {100, 100, true}, {100, 7, true}, {100, 0, true}} {
		t.Run(fmt.Sprintf("mode%d_delta%d", tc.mode, tc.delta), func(t *testing.T) {
			id := user()
			g.tolerance = tc.mode
			o := create(id, int64(100+i))
			g.tolerance = 0 // configuration changes never reprice a live order
			d := deposit(o, tc.delta)
			_, err := g.recordDeposit(ctx, d)
			require.NoError(t, err)
			got, err := s.GetGateUSDTOrder(ctx, id, o.TradeNo)
			require.NoError(t, err)
			if tc.want {
				require.Equal(t, gateAmount(d.Micros), got.PaidAmount)
				assertCredit(id, o.Amount)
			} else {
				require.Equal(t, "PENDING", got.Status)
				assertCredit(id, 0)
			}
		})
	}
	t.Run("late scan versus late payment", func(t *testing.T) {
		for i, delta := range []int64{899, 900} {
			id := user()
			o := create(id, int64(21+i))
			execSQL(`UPDATE gate_usdt_orders SET created_at=created_at-interval '1 hour',expires_at=expires_at-interval '1 hour' WHERE trade_no=$1`, o.TradeNo)
			d := deposit(o, 0)
			d.Timestamp += delta - 3600
			w.deposits = []tronwallet.Deposit{d}
			require.NoError(t, s.reconcileGateUSDT(ctx))
			got, err := s.GetGateUSDTOrder(ctx, id, o.TradeNo)
			require.NoError(t, err)
			if delta == 899 {
				require.Equal(t, "COMPLETED", got.Status)
				assertCredit(id, o.Amount)
			} else {
				require.Equal(t, "REVIEW", got.Status)
				require.Empty(t, got.ReviewTxID)
				assertCredit(id, 0)
				// Late transaction remains uncredited even if an earlier on-time
				// transfer becomes visible only in a subsequent scan.
				valid := deposit(o, 0)
				valid.Timestamp = d.Timestamp - 1
				w.deposits = []tronwallet.Deposit{d, valid}
				require.NoError(t, s.reconcileGateUSDT(ctx))
				got, err = s.GetGateUSDTOrder(ctx, id, o.TradeNo)
				require.NoError(t, err)
				require.Equal(t, valid.TxID, got.TxID)
				assertCredit(id, o.Amount)
				var outcome string
				require.NoError(t, db.QueryRow(`SELECT outcome FROM gate_usdt_receipts WHERE tx_id=$1`, d.TxID).Scan(&outcome))
				require.Equal(t, "LATE", outcome)
			}
		}
	})
	t.Run("ambiguous amount with a completed neighbor", func(t *testing.T) {
		first, second := user(), user()
		o := create(first, 53)
		execSQL(`UPDATE gate_usdt_orders SET tolerance=100,pay_micros=53001000 WHERE trade_no=$1`, o.TradeNo)
		o.PayAmount = "53.001000"
		_, err := g.recordDeposit(ctx, deposit(o, 0))
		require.NoError(t, err)
		assertCredit(first, 53)
		// Synthesize a conflicting imported quote bypassing the creation guard.
		execSQL(`INSERT INTO gate_usdt_orders(trade_no,user_id,credit_usd,pay_micros,address,tolerance,created_at,expires_at)
			SELECT $1,$2,credit_usd,pay_micros+50,address,tolerance,created_at,expires_at FROM gate_usdt_orders WHERE trade_no=$3`,
			"gu_"+strings.Repeat("c", 32), second, o.TradeNo)
		d := deposit(o, 50)
		_, err = g.recordDeposit(ctx, d)
		require.NoError(t, err)
		var outcome string
		require.NoError(t, db.QueryRow(`SELECT outcome FROM gate_usdt_receipts WHERE tx_id=$1`, d.TxID).Scan(&outcome))
		require.Equal(t, "AMBIGUOUS", outcome)
		assertCredit(second, 0)
	})
	t.Run("expired orders retain their reservation and count against the rolling cap", func(t *testing.T) {
		id := user()
		for i := 0; i < gateOrderLimit; i++ {
			o := create(id, 6)
			execSQL(`UPDATE gate_usdt_orders SET created_at=created_at-interval '1 hour',expires_at=expires_at-interval '1 hour' WHERE trade_no=$1`, o.TradeNo)
		}
		_, err := s.CreateGateUSDTOrder(ctx, id, 6)
		require.Equal(t, "GATE_USDT_LIMIT", infraerrors.Reason(err))
		items, n, err := s.ListGateUSDTOrders(ctx, id, 2, 5, "EXPIRED")
		require.NoError(t, err)
		require.Len(t, items, 5)
		require.Equal(t, int64(gateOrderLimit), n)
	})
	for i, reason := range []string{"MANUAL_CREDIT", "USER_INACTIVE", "MANUAL_CREDIT"} {
		t.Run(reason, func(t *testing.T) {
			id := user()
			o := create(id, int64(30+i))
			d := deposit(o, 0)
			switch i {
			case 0:
				execSQL(`INSERT INTO redeem_codes(code,type,status,used_by,value) VALUES('admin','admin_balance','used',$1,1)`, id)
			case 1:
				execSQL(`UPDATE users SET status='disabled' WHERE id=$1`, id)
			case 2:
				execSQL(`INSERT INTO redeem_codes(code,type,status,used_by,value,notes) VALUES('manual','balance','used',$1,1,$2)`, id, "manually settled "+o.TradeNo)
			}
			_, err := g.recordDeposit(ctx, d)
			require.NoError(t, err)
			_, err = g.recordDeposit(ctx, d)
			require.NoError(t, err)
			items, n, err := s.AdminListGateUSDTOrders(ctx, id, 1, 10, "REVIEW")
			require.NoError(t, err)
			require.Equal(t, int64(1), n)
			require.Equal(t, reason, items[0].ReviewReason)
			require.Equal(t, d.TxID, items[0].ReviewTxID)
			require.Equal(t, id, items[0].UserID)
			require.Empty(t, items[0].TxID)
			assertCredit(id, 0)
		})
	}
	t.Run("failed audit rolls back and retry succeeds", func(t *testing.T) {
		id := user()
		o := create(id, 77)
		d := deposit(o, 0)
		execSQL(`ALTER TABLE payment_audit_logs ADD CONSTRAINT simulate_failure CHECK (action <> 'GATE_USDT_CREDITED') NOT VALID`)
		_, err := g.recordDeposit(ctx, d)
		require.Error(t, err)
		assertCredit(id, 0)
		execSQL(`ALTER TABLE payment_audit_logs DROP CONSTRAINT simulate_failure`)
		_, err = g.recordDeposit(ctx, d)
		require.NoError(t, err)
		assertCredit(id, 77)
	})
	t.Run("unverified transfer is retried, unrelated dust is not looked up", func(t *testing.T) {
		id := user()
		o := create(id, 91)
		dust := deposit(o, 0)
		dust.Micros = 1
		w.deposits = []tronwallet.Deposit{deposit(o, 0), dust}
		w.verifyErr = errors.New("not solidified")
		before := w.verified
		require.Error(t, s.reconcileGateUSDT(ctx))
		require.Equal(t, before+1, w.verified)
		assertCredit(id, 0)
		w.verifyErr = nil
		require.NoError(t, s.reconcileGateUSDT(ctx))
		assertCredit(id, 91)
		before = w.verified
		require.NoError(t, s.reconcileGateUSDT(ctx))
		require.Equal(t, before, w.verified, "recorded receipts need no further lookups")
	})
	t.Run("manual settlement", func(t *testing.T) {
		balance := func(uid int64) string {
			var v string
			require.NoError(t, db.QueryRow(`SELECT balance::numeric(20,6)::text FROM users WHERE id=$1`, uid).Scan(&v))
			return v
		}
		receive := func(d tronwallet.Deposit) string {
			_, err := g.recordDeposit(ctx, d)
			require.NoError(t, err)
			return d.TxID
		}
		settle := func(o *GateUSDTOrder, tx, amount string, confirm bool) error {
			_, err := s.SettleGateUSDTOrder(ctx, 1, o.TradeNo, tx, amount, confirm)
			return err
		}
		reason := func(want string, err error) {
			t.Helper()
			require.Equal(t, want, infraerrors.Reason(err))
		}
		id := user()
		o := create(id, 40)
		short := deposit(o, 0)
		short.Micros = 39_500_000 // underpaid, therefore unmatched
		tx := receive(short)
		reason("GATE_USDT_TX_INVALID", settle(o, "xyz", "1.000000", false))
		reason("GATE_USDT_TX_NOT_FOUND", settle(o, strings.Repeat("f", 64), "1.000000", false))
		p, err := s.PreviewGateUSDTSettlement(ctx, o.TradeNo, strings.ToUpper(tx))
		require.NoError(t, err)
		require.Equal(t, "39.500000", p.CreditAmount)
		require.Equal(t, "0.500000", balance(id), "preview must not credit")
		reason("GATE_USDT_AMOUNT_CHANGED", settle(o, tx, "40.000000", false))
		w.verifyErr = errors.New("reorg")
		reason("GATE_USDT_TX_UNVERIFIED", settle(o, tx, "39.500000", false))
		w.verifyErr = nil
		_, err = s.SettleGateUSDTOrder(ctx, 0, o.TradeNo, tx, "39.500000", false)
		reason("FORBIDDEN", err)

		var wg sync.WaitGroup
		errs := make([]error, 6)
		for i := range errs {
			wg.Go(func() { errs[i] = settle(o, tx, "39.500000", false) })
		}
		wg.Wait()
		wins := 0
		for _, err := range errs {
			if err == nil {
				wins++
			} else {
				reason("GATE_USDT_SETTLED", err)
			}
		}
		require.Equal(t, 1, wins)
		require.Equal(t, "40.000000", balance(id))
		got, err := s.GetGateUSDTOrder(ctx, id, o.TradeNo)
		require.NoError(t, err)
		require.Equal(t, "COMPLETED", got.Status)
		require.Equal(t, "39.500000", got.Credited)
		var operator string
		require.NoError(t, db.QueryRow(`SELECT operator FROM payment_audit_logs WHERE order_id=$1 AND action='GATE_USDT_SETTLED'`, o.TradeNo).Scan(&operator))
		require.Equal(t, "admin:1", operator)

		require.Equal(t, tx, got.TxID)
		require.Equal(t, "39.500000", got.PaidAmount)
		_, n, err := s.AdminListGateUSDTOrders(ctx, id, 1, 10, "COMPLETED")
		require.NoError(t, err)
		require.Equal(t, int64(1), n)
		// Paying the settled order again is recorded, never credited.
		again := receive(deposit(o, 0))
		var outcome string
		require.NoError(t, db.QueryRow(`SELECT outcome FROM gate_usdt_receipts WHERE tx_id=$1`, again).Scan(&outcome))
		require.Equal(t, "SECOND_TRANSFER", outcome)
		require.Equal(t, "40.000000", balance(id))
		// Even a scanner that matched before the settlement cannot credit it.
		stale, err := db.BeginTx(ctx, nil)
		require.NoError(t, err)
		micros, _ := gateParseMicros(o.PayAmount)
		c := gateCandidate{tradeNo: o.TradeNo, userID: id, usd: 40, pay: micros}
		require.Error(t, c.credit(ctx, stale, gateCredit{txID: strings.Repeat("e", 64), paid: micros, at: o.CreatedAt, micros: 40 * gateMicros}))
		require.NoError(t, stale.Rollback())

		// The same transaction cannot pay a second order.
		o2 := create(id, 41)
		reason("GATE_USDT_TX_USED", settle(o2, tx, "39.500000", false))

		// A late exact payment credits face value, but never another user.
		execSQL(`UPDATE gate_usdt_orders SET created_at=created_at-interval '1 hour',expires_at=expires_at-interval '1 hour' WHERE trade_no=$1`, o2.TradeNo)
		tx2 := receive(deposit(o2, 0))
		thief := user()
		stolen := create(thief, 42)
		execSQL(`UPDATE gate_usdt_orders SET created_at=created_at-interval '1 hour',expires_at=expires_at-interval '1 hour' WHERE trade_no=$1`, stolen.TradeNo)
		reason("GATE_USDT_TX_MISMATCH", settle(stolen, tx2, o2.PayAmount, false))
		execSQL(`INSERT INTO redeem_codes(code,type,status,used_by,value) VALUES('admin-settle','admin_balance','used',$1,1)`, id)
		reason("GATE_USDT_MANUAL_CREDIT", settle(o2, tx2, "41.000000", false))
		require.Equal(t, "40.000000", balance(id))
		require.NoError(t, settle(o2, tx2, "41.000000", true))
		require.Equal(t, "81.000000", balance(id))
		require.Equal(t, "0.500000", balance(thief))

		// A payment made before the order existed is not eligible.
		o3 := create(thief, 43)
		early := deposit(o3, 0)
		early.Micros, early.Timestamp = 43_000_000, early.Timestamp-1
		reason("GATE_USDT_TX_MISMATCH", settle(o3, receive(early), "43.000000", false))
	})
	t.Run("scanner lock and incomplete history", func(t *testing.T) {
		id := user()
		o := create(id, 88)
		w.deposits = []tronwallet.Deposit{deposit(o, 0)}
		before := w.scans
		tx, err := db.BeginTx(ctx, nil)
		require.NoError(t, err)
		defer tx.Rollback()
		_, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, hashAdvisoryLockID(gateRoundLock))
		require.NoError(t, err)
		require.NoError(t, s.reconcileGateUSDT(ctx))
		require.Equal(t, before, w.scans)
		require.NoError(t, tx.Rollback())
		w.err = errors.New("partial page")
		require.Error(t, s.reconcileGateUSDT(ctx))
		assertCredit(id, 0)
		w.err = nil
		require.NoError(t, s.reconcileGateUSDT(ctx))
		assertCredit(id, 88)
	})
}
