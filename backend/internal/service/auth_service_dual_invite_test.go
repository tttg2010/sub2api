//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

// dualInviteAffiliateRepoStub only implements the affiliate lookups used by
// the registration path; unrelated repository methods intentionally panic.
type dualInviteAffiliateRepoStub struct {
	AffiliateRepository
	owners map[string]int64
	binds  []struct {
		userID    int64
		inviterID int64
	}
}

func (r *dualInviteAffiliateRepoStub) EnsureUserAffiliate(_ context.Context, userID int64) (*AffiliateSummary, error) {
	return &AffiliateSummary{UserID: userID, AffCode: "SELF"}, nil
}

func (r *dualInviteAffiliateRepoStub) GetAffiliateByCode(_ context.Context, code string) (*AffiliateSummary, error) {
	if owner, ok := r.owners[code]; ok {
		return &AffiliateSummary{UserID: owner, AffCode: code}, nil
	}
	return nil, ErrAffiliateProfileNotFound
}

func (r *dualInviteAffiliateRepoStub) BindInviter(_ context.Context, userID, inviterID int64) (bool, error) {
	r.binds = append(r.binds, struct {
		userID    int64
		inviterID int64
	}{userID: userID, inviterID: inviterID})
	return true, nil
}

func newDualInviteAuthService(userRepo UserRepository, redeemRepo RedeemCodeRepository, owners map[string]int64) (*AuthService, *dualInviteAffiliateRepoStub) {
	affRepo := &dualInviteAffiliateRepoStub{owners: owners}
	cfg := &config.Config{
		JWT:     config.JWTConfig{Secret: "test-secret", ExpireHour: 1},
		Default: config.DefaultConfig{UserBalance: 3.5, UserConcurrency: 2},
	}
	settingService := NewSettingService(&settingRepoStub{values: map[string]string{
		SettingKeyRegistrationEnabled:   "true",
		SettingKeyInvitationCodeEnabled: "true",
		SettingKeyAffiliateEnabled:      "true",
	}}, cfg)
	svc := newOAuthEmailFlowAuthService(userRepo, redeemRepo, &refreshTokenCacheStub{}, nil, nil, &userPlatformQuotaRepoStub{})
	svc.settingService = settingService
	svc.affiliateService = NewAffiliateService(affRepo, settingService, nil, nil)
	return svc, affRepo
}

func TestAuthService_Register_AcceptsAffiliateCodeWhenInvitationCodeEnabled(t *testing.T) {
	userRepo := newRaceSafeUserRepo()
	redeemRepo := &raceSafeRedeemRepo{codes: map[string]*RedeemCode{}}
	svc, affRepo := newDualInviteAuthService(userRepo, redeemRepo, map[string]int64{"648AVJ9TMXTF": 7})

	_, user, err := svc.RegisterWithVerification(context.Background(), "aff@example.com", "Password123!", "", "", "648AVJ9TMXTF", "")
	require.NoError(t, err)
	require.NotNil(t, user)
	require.Len(t, affRepo.binds, 1)
	require.Equal(t, int64(7), affRepo.binds[0].inviterID)
	require.Empty(t, redeemRepo.codes)
}

func TestAuthService_Register_StillAcceptsRedeemInvitationCode(t *testing.T) {
	userRepo := newRaceSafeUserRepo()
	const code = "INVITE-REAL-001"
	redeemRepo := &raceSafeRedeemRepo{codes: map[string]*RedeemCode{
		code: {ID: 1, Code: code, Type: RedeemTypeInvitation, Status: StatusUnused},
	}}
	svc, affRepo := newDualInviteAuthService(userRepo, redeemRepo, nil)

	_, user, err := svc.RegisterWithVerification(context.Background(), "invite@example.com", "Password123!", "", "", code, "")
	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, StatusUsed, redeemRepo.codes[code].Status)
	require.Empty(t, affRepo.binds)
}

func TestAuthService_Register_RejectsUnknownCodeWhenInvitationCodeEnabled(t *testing.T) {
	userRepo := newRaceSafeUserRepo()
	redeemRepo := &raceSafeRedeemRepo{codes: map[string]*RedeemCode{}}
	svc, _ := newDualInviteAuthService(userRepo, redeemRepo, map[string]int64{"VALIDAFFCODE": 7})

	_, _, err := svc.RegisterWithVerification(context.Background(), "bad@example.com", "Password123!", "", "", "UNKNOWNCODE", "")
	require.ErrorIs(t, err, ErrInvitationCodeInvalid)
	ok, existsErr := userRepo.ExistsByEmail(context.Background(), "bad@example.com")
	require.NoError(t, existsErr)
	require.False(t, ok)
}
