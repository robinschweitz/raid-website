import { useCallback, useState } from 'react'
import { api, ApiError } from '../api'
import type { ReplacementRequest } from '../types'
import { useVisiblePolling } from '../visiblePolling'
import { ErrorMessage } from './ErrorMessage'
import { ResponseCountdown } from './ResponseCountdown'

// Shows the signed-in player's open replacement requests on every page (FR-13.19).
export function ReplacementRequestInbox() {
  const [requests, setRequests] = useState<ReplacementRequest[]>([])
  const [pending, setPending] = useState(false)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')

  const refresh = useCallback(async () => {
    try {
      setRequests(await api.get<ReplacementRequest[]>('/api/v1/replacement-requests/mine'))
    } catch {
      // A failed background check stays quiet; the next one follows shortly.
    }
  }, [])
  useVisiblePolling(refresh, 15000)

  const respond = async (request: ReplacementRequest, action: 'ACCEPT' | 'DECLINE') => {
    if (pending) return
    setPending(true)
    setError('')
    setMessage('')
    try {
      await api.post('/api/v1/replacement-requests/' + request.id + '/respond', { action })
      setMessage(action === 'ACCEPT' ? 'Danke! Du stehst jetzt in der Aufstellung.' : 'Du hast die Ersatzanfrage abgelehnt.')
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Deine Antwort konnte nicht gespeichert werden.')
    }
    await refresh()
    setPending(false)
  }

  if (requests.length === 0 && !error && !message) return null
  return (
    <aside className="card replacement-inbox" aria-label="Ersatzanfragen">
      {requests.length > 0 && <strong className="replacement-inbox-title">Du wirst am Grill gebraucht!</strong>}
      {error && <ErrorMessage>{error}</ErrorMessage>}
      {message && <p className="replacement-inbox-message" role="status"><span>{message}</span><button type="button" onClick={() => setMessage('')}>Schließen</button></p>}
      {requests.map((request) => (
        <article className="replacement-row" key={request.id}>
          <div>
            <strong>{request.raid_name || 'Raid #' + request.raid_id}</strong>
            <p>Kannst du als {request.candidate_character_name} ({request.candidate_spec}) für {request.target_character_name} einspringen?</p>
            <ResponseCountdown expiresAt={request.expires_at} />
          </div>
          <div className="replacement-actions">
            <button type="button" className="primary-action" disabled={pending} onClick={() => void respond(request, 'ACCEPT')}>{pending ? 'Speichere…' : 'Annehmen'}</button>
            <button type="button" disabled={pending} onClick={() => void respond(request, 'DECLINE')}>Ablehnen</button>
          </div>
        </article>
      ))}
    </aside>
  )
}
