package service

import (
	"context"
	"strings"
	"testing"
)

type agentSettingsRepoStub struct {
	values map[string]string
	err    error
}

// 只用到 GetValue；其他方法返回 nil 以满足接口。
func (s *agentSettingsRepoStub) Get(context.Context, string) (*Setting, error) { return nil, nil }
func (s *agentSettingsRepoStub) GetValue(_ context.Context, key string) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	v, ok := s.values[key]
	if !ok {
		return "", nil
	}
	return v, nil
}
func (s *agentSettingsRepoStub) Set(context.Context, string, string) error { return nil }
func (s *agentSettingsRepoStub) GetMultiple(context.Context, []string) (map[string]string, error) {
	return nil, nil
}
func (s *agentSettingsRepoStub) SetMultiple(context.Context, map[string]string) error { return nil }
func (s *agentSettingsRepoStub) GetAll(context.Context) (map[string]string, error)    { return nil, nil }
func (s *agentSettingsRepoStub) Delete(context.Context, string) error                 { return nil }

func TestGetAgentSupportWeChatFallsBackToMock(t *testing.T) {
	cases := map[string]string{
		"missing value":     "",
		"blank value":       "   ",
		"empty JSON object": "{}",
		"malformed JSON":    "{",
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			svc := &SettingService{settingRepo: &agentSettingsRepoStub{values: map[string]string{
				SettingKeyAgentSupportWeChat: raw,
			}}}
			got := svc.GetAgentSupportWeChat(context.Background())
			if got.Handle != mockAgentSupportContact.Handle {
				t.Fatalf("handle = %q, want mock %q", got.Handle, mockAgentSupportContact.Handle)
			}
			if got.QRURL != mockAgentSupportContact.QRURL {
				t.Fatalf("qr = %q, want mock", got.QRURL)
			}
			if !strings.Contains(got.Note, "MOCK") {
				t.Fatalf("note missing MOCK marker: %q", got.Note)
			}
		})
	}
}

func TestGetAgentSupportWeChatConfiguredOverridesMock(t *testing.T) {
	svc := &SettingService{settingRepo: &agentSettingsRepoStub{values: map[string]string{
		SettingKeyAgentSupportWeChat: `{"handle":"real-support","qr_url":"https://example.com/qr.png","note":"24h 客服"}`,
	}}}
	got := svc.GetAgentSupportWeChat(context.Background())
	if got.Handle != "real-support" {
		t.Fatalf("handle = %q", got.Handle)
	}
	if got.QRURL != "https://example.com/qr.png" {
		t.Fatalf("qr = %q", got.QRURL)
	}
	if got.Note != "24h 客服" {
		t.Fatalf("note = %q", got.Note)
	}
}
