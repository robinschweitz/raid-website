import { useCallback, useEffect, useState } from 'react'
import { api, ApiError } from '../api'
import { useAuth } from '../auth'
import { ErrorMessage } from './ErrorMessage'

interface InboxRequest {
  id: number
  raid_id: number
  raid_name?: string
  target_player_id: number
  target_player_name?: string
  target_character_name?: string
  candidate_spec: string
  candidate_role: 'TANK' | 'HEAL' | 'DD'
  status: 'PENDING' | 'ASSIGNED' | 'DECLINED' | 'LEAD_DECISION' | 'CANCELLED' | 'SUPERSEDED'
  requested_at: string
  expires_at: string
}

const roleName = (role: InboxRequest['candidate_role']) =>
  role === 'TANK' ? 'Tank' : role === 'HEAL' ? 'Heiler' : 'Schadensausteiler'

export function ReplacementRequestInbox() {
  const { player } = useAuth()
  const [requests, setRequests] = useState<InboxRequest[]>([])
  const [loading, setLoading] = useState(false)
  const [workingID, setWorkingID] = useState<number | null>(null)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')
  const [now, setNow] = useState(Date.now())

  const refresh = useCallback(async () => {
    if (!player) return
    setLoading(true)
    try {
      const rows = await api.get<InboxRequest[]>('/api/v1/replacement-requests/mine')
      setRequests(rows)
      setError('')
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Ersatzanfragen konnten nicht geladen werden.')
    } finally {
      setLoading(false)
    }
  }, [player])

  useEffect(() => {
    void refresh()
    const poll = window.setInterval(() => {
      void refresh()
    }, 15000)
    const clock = window.setInterval(() => setNow(Date.now()), 1000)
    return () => {
      window.clearInterval(poll)
      window.clearInterval(clock)
    }
  }, [refresh])

  const respond = async (request: InboxRequest, action: 'ACCEPT' | 'DECLINE') => {
    if (workingID != null) return
    setWorkingID(request.id)
    setError('')
    setMessage('')
    try {
      await api.post('/api/v1/replacement-requests/' + request.id + '/respond', { action })
      setMessage(action === 'ACCEPT' ? 'Du hast den Ersatzplatz übernommen.' : 'Du hast die Ersatzanfrage abgelehnt.')
      await refresh()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Deine Antwort konnte nicht gespeichert werden.')
      await refresh()
    } finally {
      setWorkingID(null)
    }
  }

  if (!player) return null
  const remaining = (request: InboxRequest) => {
    const ms = Math.max(0, Date.parse(request.expires_at) - now)
    return Math.floor(ms / 60000) + ':' + String(Math.floor(ms / 1000) % 60).padStart(2, '0')
  }

  if (!loading && requests.length === 0 && !error && !message) return null
  return (
    <aside className="replacement-inbox" aria-label="Ersatzanfragen">
      <div className="replacement-inbox-heading">
        <strong>Du wirst am Grill gebraucht!</strong>
        <span className="muted">{loading ? 'Aktualisiere…' : requests.length + ' offene Anfrage(n)'}</span>
      </div>
      {error && <ErrorMessage>{error}</ErrorMessage>}
      {message && <p className="success-message" role="status">{message}</p>}
      {requests.map((request) => (
        <article className="replacement-inbox-request" key={request.id}>
          <div>
            <strong>{request.raid_name || 'Raid #' + request.raid_id}</strong>
            <p>Du wurdest für den Platz von {request.target_player_name || 'einem Spieler'} ausgewählt.</p>
            <span className="muted">{request.target_character_name || 'Raidplatz'} · {request.candidate_spec} · {roleName(request.candidate_role)}</span>
            <span className="replacement-request-countdown">Antwortfrist: {remaining(request)}</span>
          </div>
          <div className="replacement-inbox-actions">
            <button type="button" className="primary-action" disabled={workingID != null} onClick={() => void respond(request, 'ACCEPT')}>
              {workingID === request.id ? 'Speichere…' : 'Annehmen'}
            </button>
            <button type="button" className="danger-action" disabled={workingID != null} onClick={() => void respond(request, 'DECLINE')}>Ablehnen</button>
          </div>
        </article>
      ))}
    </aside>
  )
}
