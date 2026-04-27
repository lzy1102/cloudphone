export function buildSecureWsUrl(wsUrl: string): string {
  const isSecure = window.location.protocol === 'https:'
  if (!isSecure) return wsUrl

  let url = wsUrl
  if (url.startsWith('ws://')) {
    url = 'wss://' + url.substring(5)
  }
  try {
    const urlObj = new URL(url)
    if (urlObj.port && urlObj.port !== '443' && urlObj.port !== window.location.port) {
      url = `${urlObj.protocol}//${window.location.host}${urlObj.pathname}${urlObj.search}`
    }
  } catch {}
  return url
}
