export function screenToDeviceCoords(screenX: number, screenY: number, element: HTMLElement): { x: number; y: number } | null {
  const rect = element.getBoundingClientRect()
  if (rect.width === 0 || rect.height === 0) return null

  const relX = (screenX - rect.left) / rect.width
  const relY = (screenY - rect.top) / rect.height

  if (relX < 0 || relX > 1 || relY < 0 || relY > 1) return null

  return {
    x: Math.round(relX * 10000),
    y: Math.round(relY * 10000),
  }
}

export function getObjectFitContentRect(el: HTMLElement, naturalWidth: number, naturalHeight: number, fit: 'contain' | 'cover' = 'contain') {
  const rect = el.getBoundingClientRect()
  const elWidth = rect.width
  const elHeight = rect.height
  if (naturalWidth <= 0 || naturalHeight <= 0 || elWidth <= 0 || elHeight <= 0) {
    return { left: 0, top: 0, width: elWidth, height: elHeight }
  }
  const elRatio = elWidth / elHeight
  const contentRatio = naturalWidth / naturalHeight
  let contentWidth: number, contentHeight: number
  if (fit === 'cover') {
    if (contentRatio > elRatio) {
      contentHeight = elHeight
      contentWidth = elHeight * contentRatio
    } else {
      contentWidth = elWidth
      contentHeight = elWidth / contentRatio
    }
  } else {
    if (contentRatio > elRatio) {
      contentWidth = elWidth
      contentHeight = elWidth / contentRatio
    } else {
      contentHeight = elHeight
      contentWidth = elHeight * contentRatio
    }
  }
  return { left: (elWidth - contentWidth) / 2, top: (elHeight - contentHeight) / 2, width: contentWidth, height: contentHeight }
}

export function screenToDeviceWithObjectFit(screenX: number, screenY: number, element: HTMLElement, videoWidth: number, videoHeight: number, fit: 'contain' | 'cover' = 'contain'): { x: number; y: number } {
  const rect = element.getBoundingClientRect()
  if (rect.width <= 0 || rect.height <= 0) return { x: 0, y: 0 }

  const relX = screenX - rect.left
  const relY = screenY - rect.top

  let contentX: number, contentY: number, contentW: number, contentH: number

  if (element instanceof HTMLVideoElement) {
    const naturalW = element.videoWidth || videoWidth
    const naturalH = element.videoHeight || videoHeight
    const contentRect = getObjectFitContentRect(element, naturalW, naturalH, fit)
    contentX = relX - contentRect.left
    contentY = relY - contentRect.top
    contentW = contentRect.width
    contentH = contentRect.height
  } else {
    const contentRect = getObjectFitContentRect(element, videoWidth, videoHeight, fit)
    contentX = relX - contentRect.left
    contentY = relY - contentRect.top
    contentW = contentRect.width
    contentH = contentRect.height
  }

  if (contentW <= 0 || contentH <= 0) return { x: 0, y: 0 }
  if (contentX < 0 || contentY < 0 || contentX > contentW || contentY > contentH) return { x: 0, y: 0 }

  return {
    x: Math.round((contentX / contentW) * 10000),
    y: Math.round((contentY / contentH) * 10000),
  }
}
