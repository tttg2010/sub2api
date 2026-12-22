/**
 * Opens imToken on its asset page. imToken documents no route that prefills a
 * TRC20 transfer, so the user still pastes the address and amount. This link
 * carries no order data and proves nothing about payment.
 *
 * https://imtoken.gitbook.io/developers/products/deep-linking
 */
export const IMTOKEN_ASSETS_LINK = 'imtokenv2://navigate/AssetsTab'

/** A custom scheme does nothing on desktop, so only offer it on phones and tablets. */
export function isMobileBrowser(): boolean {
  if (/Android|iPhone|iPad|iPod/i.test(navigator.userAgent)) return true
  // iPadOS identifies itself as macOS.
  return /Macintosh/i.test(navigator.userAgent) && navigator.maxTouchPoints > 1
}
