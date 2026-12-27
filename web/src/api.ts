import { supportSession } from './supportSession'
import { handleReplacementDemoRequest, isReplacementDemoPath } from './replacementDemoApi'

// The authorization guards answer in English; the UI always shows German.
function germanGuardMessage(code: string, message?: string): string | undefined {
  if (code === 'forbidden' && message === 'insufficient permissions') return 'Dafür fehlt dir die Berechtigung.'
  if (code === 'unauthenticated' && message === 'login required') return 'Bitte melde dich an.'
  if (code === 'mfa_setup_required') return 'Als Admin musst du zuerst einen zweiten Faktor (Authenticator-App oder Sicherheitsschlüssel) einrichten.'
  if (code === 'last_admin') return 'Es muss mindestens ein aktiver Admin bleiben. Mach zuerst einen anderen Spieler zum Admin.'
  if (code === 'already_anonymised') return 'Dieser Spieler wurde bereits anonymisiert.'
  return message
}

export class ApiError extends Error {
  status: number
  code: string
  data?: unknown

  constructor(status: number, code: string, message: string, data?: unknown) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.data = data
  }
}

let csrfToken = ''

async function ensureCSRFToken(): Promise<string> {
  if (csrfToken) return csrfToken
  const token = await request<{ token: string }>('GET', '/api/v1/auth/csrf')
  csrfToken = token.token
  return csrfToken
}

// RequestOptions lets a caller abort a request it no longer waits for.
export type RequestOptions = { signal?: AbortSignal }

async function request<T>(method: string, path: string, body?: unknown, envelope = false, options: RequestOptions = {}): Promise<T> {
  // Only the isolated demo hash route uses fixtures; production calls always reach the real API.
  if (isReplacementDemoPath()) return handleReplacementDemoRequest<T>(method, path, body)
  const headers: Record<string, string> = body !== undefined ? { 'Content-Type': 'application/json' } : {}
  const support = supportSession()
  if (support) headers['X-Player-View'] = support.id
  if (!['GET', 'HEAD', 'OPTIONS'].includes(method)) {
    headers['X-CSRF-Token'] = await ensureCSRFToken()
  }
  const res = await fetch(path, {
    method,
    credentials: 'include',
    headers: Object.keys(headers).length > 0 ? headers : undefined,
    body: body !== undefined ? JSON.stringify(body) : undefined,
    signal: options.signal,
  })
  if (res.status === 204) {
    return undefined as T
  }
  const text = await res.text()
  let json: unknown = undefined
  if (text) {
    try {
      json = JSON.parse(text)
    } catch {
      json = undefined
    }
  }
  if (!res.ok) {
    const env = json as { error?: { code?: string; message?: string }; data?: unknown } | undefined
    const code = env?.error?.code ?? 'error'
    throw new ApiError(res.status, code, germanGuardMessage(code, env?.error?.message) ?? res.statusText, env?.data)
  }
  if (!envelope && json && typeof json === 'object' && 'data' in json) {
    return (json as { data: T }).data
  }
  return json as T
}

export const api = {
  downloadJSON: async (path: string, filename: string) => {
    const data = await request<unknown>('GET', path)
    const url = URL.createObjectURL(new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' }))
    try {
      const link = document.createElement('a')
      link.href = url
      link.download = filename
      document.body.appendChild(link)
      link.click()
      link.remove()
    } finally { URL.revokeObjectURL(url) }
  },
  get: <T>(path: string) => request<T>('GET', path),
  post: <T>(path: string, body?: unknown, options?: RequestOptions) => request<T>('POST', path, body, false, options),
  postEnvelope: <T>(path: string, body?: unknown) => request<T>('POST', path, body, true),
  put: <T>(path: string, body?: unknown) => request<T>('PUT', path, body),
  patch: <T>(path: string, body?: unknown) => request<T>('PATCH', path, body),
  del: <T>(path: string, body?: unknown, options?: RequestOptions) => request<T>('DELETE', path, body, false, options),
}
