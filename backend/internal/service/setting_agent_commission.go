package service

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

// Agent commission 功能开关与配置项（V1.2）。

// IsAgentCommissionEnabled 返回代理佣金总开关。默认关闭以保证旧行为不变。
func (s *SettingService) IsAgentCommissionEnabled(ctx context.Context) bool {
	if s == nil || s.settingRepo == nil {
		return false
	}
	value, err := s.settingRepo.GetValue(ctx, SettingKeyAgentCommissionEnabled)
	if err != nil {
		return false
	}
	return value == "true"
}

// GetAgentDefaultBaseRateBp 返回平台结算底价基点；默认 3000（3 折）。
// 合理区间为 [0, 10000]；超出范围或非数字按默认值处理。
func (s *SettingService) GetAgentDefaultBaseRateBp(ctx context.Context) int {
	const fallback = 3000
	if s == nil || s.settingRepo == nil {
		return fallback
	}
	value, err := s.settingRepo.GetValue(ctx, SettingKeyAgentDefaultBaseRateBp)
	if err != nil {
		return fallback
	}
	v, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || v < 0 || v > AgentDiscountRateMax {
		return fallback
	}
	return v
}

// mockAgentSupportContact V1.2 过渡期的占位客服微信联系方式。
// 真实客服微信号与二维码配置就位之前，代理工作台弹窗直接展示这组 mock，
// 保证流程可以走通；Note 字段显式标注 MOCK，前端会把提示放在显眼位置。
// 二维码使用公开免费的 placeholder 图片服务，避免引入任何可被误认为客服的素材。
var mockAgentSupportContact = AgentSupportContact{
	Handle: "usmanta-support-mock",
	QRURL:  "https://placehold.co/320x320/0F766E/FFFFFF/png?text=MOCK+QR",
	Note:   "示例客服微信（MOCK）：用于联调与演示，请勿对外发送。正式上线前在设置里替换为真实客服微信号和二维码。",
}

// GetAgentSupportWeChat 返回客服微信配置。
// 任何解析失败或字段缺失都回退到占位 mock，由代理端据此渲染弹窗；
// 管理员一旦配置了 handle 或 qr_url，就完全覆盖 mock，不再回退。
func (s *SettingService) GetAgentSupportWeChat(ctx context.Context) AgentSupportContact {
	if s == nil || s.settingRepo == nil {
		return mockAgentSupportContact
	}
	value, err := s.settingRepo.GetValue(ctx, SettingKeyAgentSupportWeChat)
	if err != nil || strings.TrimSpace(value) == "" {
		return mockAgentSupportContact
	}
	var out struct {
		Handle string `json:"handle"`
		QRURL  string `json:"qr_url"`
		Note   string `json:"note"`
	}
	if err := json.Unmarshal([]byte(value), &out); err != nil {
		return mockAgentSupportContact
	}
	contact := AgentSupportContact{
		Handle: strings.TrimSpace(out.Handle),
		QRURL:  strings.TrimSpace(out.QRURL),
		Note:   strings.TrimSpace(out.Note),
	}
	if contact.Handle == "" && contact.QRURL == "" {
		return mockAgentSupportContact
	}
	return contact
}
