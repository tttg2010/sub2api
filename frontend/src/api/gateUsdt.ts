/**
 * Dedicated direct USDT balance top-up API.
 *
 * These endpoints deliberately do not share the ordinary payment order API:
 * order status is authoritative on the server and there is no refund or retry.
 * An administrator can only settle an order from a verified on-chain transfer.
 */

import { apiClient } from './client'
import type { BasePaginationResponse } from '@/types'
import type { GateUSDTOrder, GateUSDTSettlement } from '@/types/payment'

export interface GateUSDTOrderListParams {
  page?: number
  page_size?: number
  status?: GateUSDTOrder['status'] | string
}

export const gateUsdtAPI = {
  createOrder(amount: number) {
    return apiClient.post<GateUSDTOrder>('/payment/gate-usdt/orders', { amount })
  },

  getOrder(tradeNo: string) {
    return apiClient.get<GateUSDTOrder>(`/payment/gate-usdt/orders/${encodeURIComponent(tradeNo)}`)
  },

  getMyOrders(params?: GateUSDTOrderListParams) {
    return apiClient.get<BasePaginationResponse<GateUSDTOrder>>('/payment/gate-usdt/orders', { params })
  },

  getAdminOrders(params?: GateUSDTOrderListParams) {
    return apiClient.get<BasePaginationResponse<GateUSDTOrder>>('/admin/payment/gate-usdt/orders', { params })
  },

  previewSettlement(tradeNo: string, txId: string) {
    return apiClient.get<GateUSDTSettlement>(`/admin/payment/gate-usdt/orders/${encodeURIComponent(tradeNo)}/settlement`, { params: { tx_id: txId } })
  },

  settleOrder(tradeNo: string, payload: { tx_id: string; credit_amount: string; confirm_manual_credit: boolean }) {
    return apiClient.post<GateUSDTSettlement>(`/admin/payment/gate-usdt/orders/${encodeURIComponent(tradeNo)}/settle`, payload)
  },
}

export default gateUsdtAPI
