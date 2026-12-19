/**
 * Resizes and compresses a video frame or uploaded image file to a small JPEG data URL
 * (max 640px on longest side) for Dojah selfie verification.
 */
export async function compressBlobToJpegDataUrl(file: Blob, maxDim = 640, quality = 0.82): Promise<string> {
  const bitmapOrUrl = URL.createObjectURL(file)
  try {
    const img = await new Promise<HTMLImageElement>((resolve, reject) => {
      const el = new Image()
      el.onload = () => resolve(el)
      el.onerror = () => reject(new Error('Could not read the selected image file.'))
      el.src = bitmapOrUrl
    })
    return drawScaledJpeg(img, img.naturalWidth, img.naturalHeight, maxDim, quality)
  } finally {
    URL.revokeObjectURL(bitmapOrUrl)
  }
}

export function captureVideoFrameToJpegDataUrl(
  video: HTMLVideoElement,
  maxDim = 640,
  quality = 0.82,
): string {
  const w = video.videoWidth || 640
  const h = video.videoHeight || 480
  return drawScaledJpeg(video, w, h, maxDim, quality)
}

function drawScaledJpeg(
  source: CanvasImageSource,
  srcW: number,
  srcH: number,
  maxDim: number,
  quality: number,
): string {
  const scale = Math.min(1, maxDim / Math.max(srcW, srcH, 1))
  const width = Math.max(1, Math.round(srcW * scale))
  const height = Math.max(1, Math.round(srcH * scale))
  const canvas = document.createElement('canvas')
  canvas.width = width
  canvas.height = height
  const ctx = canvas.getContext('2d')
  if (!ctx) {
    throw new Error('Canvas 2D context unavailable')
  }
  ctx.drawImage(source, 0, 0, width, height)
  return canvas.toDataURL('image/jpeg', quality)
}
