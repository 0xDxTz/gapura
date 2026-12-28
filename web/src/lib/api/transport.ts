/**
 * The only place that touches the network. The mock backend replaces these four
 * functions; nothing else in the app knows whether a real panel is behind them.
 */
export interface Transport {
  fetch(url: string, init?: RequestInit): Promise<Response>
  events(url: string): EventSource
  socket(url: string): WebSocket
  upload(url: string, file: Blob, opts: UploadOptions): Promise<Response>
}

export interface UploadOptions {
  headers?: Record<string, string>
  signal?: AbortSignal
  onProgress?: (sent: number, total: number) => void
}

export const transport: Transport = {
  fetch: (url, init) => fetch(url, init),
  events: (url) => new EventSource(url),
  socket: (url) => new WebSocket(url),
  upload,
}

// fetch still cannot report upload progress, hence XMLHttpRequest.
function upload(url: string, file: Blob, { headers, signal, onProgress }: UploadOptions): Promise<Response> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('PUT', url)
    for (const [name, value] of Object.entries(headers ?? {})) xhr.setRequestHeader(name, value)
    xhr.upload.onprogress = (e) => onProgress?.(e.loaded, e.total)
    xhr.onload = () => resolve(new Response(xhr.status === 204 ? null : xhr.responseText, { status: xhr.status }))
    xhr.onerror = () => reject(new TypeError('network'))
    xhr.onabort = () => reject(new DOMException('Upload cancelled', 'AbortError'))
    signal?.addEventListener('abort', () => xhr.abort(), { once: true })
    if (signal?.aborted) xhr.abort()
    else xhr.send(file)
  })
}
