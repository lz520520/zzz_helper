export const artworkPath = (src) =>
  /^\/api\/art\/[a-f0-9]{64}$/.test(src || '') ? src : ''

export async function fetchArtworkURL(path, token, profile, signal) {
  if (!artworkPath(path)) throw new Error('无效的素材地址')
  const headers = {}
  if (token) headers.Authorization = 'Bearer ' + token
  if (profile) headers['X-ZZZ-Profile'] = profile
  const response = await fetch(path, { headers, signal })
  if (!response.ok) throw new Error('素材读取失败')
  const blob = await response.blob()
  signal.throwIfAborted()
  return URL.createObjectURL(blob)
}

// Keep decoded covers and portraits for as long as this inventory is open.
// Concurrent cards and consecutive slots can share the same image.
export function createArtworkCache(token, profile) {
  const controller = new AbortController()
  const images = new Map()
  async function decode(path) {
    const url = await fetchArtworkURL(path, token, profile, controller.signal)
    try {
      controller.signal.throwIfAborted()
      const image = new Image()
      image.src = url
      await image.decode()
      return image
    } catch (err) {
      URL.revokeObjectURL(url)
      throw err
    }
  }
  return {
    get(path) {
      if (!artworkPath(path) || controller.signal.aborted) return null
      if (!images.has(path)) {
        images.set(
          path,
          decode(path).catch(() => {
            images.delete(path)
            return null
          }),
        )
      }
      return images.get(path)
    },
    dispose() {
      controller.abort()
      for (const pending of images.values()) {
        pending.then((image) => {
          if (image) URL.revokeObjectURL(image.src)
        })
      }
      images.clear()
    },
  }
}
