import { describe, expect, it } from 'vitest'
import { basisPointsToDiscount, discountToBasisPoints, validRateBounds } from '../agentCustomerRate'

describe('customer discount integer conversion', () => {
  it.each([
    ['3', 3000], ['3.5', 3500], ['3.501', 3501], ['3.001', 3001],
    [' 9.999 ', 9999], ['10.000', 10000], ['0.001', 1]
  ])('converts %s exactly to %s bp', (text, expected) => {
    expect(discountToBasisPoints(text)).toBe(expected)
    expect(discountToBasisPoints(basisPointsToDiscount(expected))).toBe(expected)
  })
  it.each(['', ' ', '3.0001', '3.5010', '3e0', '-1', 'NaN', 'Infinity', '35%', '3,5', '10.001', '0', '.5', '3.', '9999999999999999'])('rejects %s without truncation', text => {
    expect(discountToBasisPoints(text)).toBeNull()
  })
  it('accepts inclusive sane bounds, rejects missing/inverted/fractional bounds', () => {
    expect(validRateBounds(3001, 9999)).toBe(true)
    expect(validRateBounds(3500, 3500)).toBe(true)
    for (const [min, max] of [[0, 10000], [3000, 10001], [4000, 3000], [NaN, 10000], [3000.5, 10000]]) {
      expect(validRateBounds(min, max)).toBe(false)
    }
  })
})
