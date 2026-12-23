/** Parse 折 as decimal text, never round/truncate fractional basis points. */
export function discountToBasisPoints(input: string): number | null {
  const match = /^(\d{1,2})(?:\.(\d{1,3}))?$/.exec(input.trim())
  if (!match) return null
  const bp = Number(match[1]) * 1000 + Number((match[2] || '').padEnd(3, '0'))
  return bp > 0 && bp <= 10000 ? bp : null
}

export function basisPointsToDiscount(bp: number): string {
  const fraction = String(bp % 1000).padStart(3, '0').replace(/0+$/, '')
  return `${Math.floor(bp / 1000)}${fraction ? `.${fraction}` : ''}`
}

export function validRateBounds(min: number, max: number): boolean {
  return Number.isInteger(min) && Number.isInteger(max) && min > 0 && max <= 10000 && min <= max
}
