/**
 * Dedicated direct USDT balance top-up API.
 *
 * These endpoints deliberately do not share the ordinary payment order API:
 * a GateUSDT order is a read-only ledger entry whose status is authoritative
 * on the server and never exposes refund/retry actions in the UI.
 */

import { apiClient } from './client'
import type { BasePaginationResponse } from '@/types'
import type { GateUSDTOrder } from '@/types/payment'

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
}

export default gateUsdtAPI
