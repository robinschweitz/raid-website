import { useState } from 'react'
import { api, ApiError } from '../api'
import { useAuth } from '../auth'
import { ErrorMessage } from './ErrorMessage'

interface LinkCode {
  code: string
  expires_at: string
}

export function DiscordLinkPanel() {
  const { player } = useAuth()
  const [link, setLink] = useState<LinkCode | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [copied, setCopied] = useState(false)

  const createCode = async () => {
    if (loading) return
    setLoading(true)
    setError('')
    setLink(null)
    setCopied(false)
    try {
      const result = await api.post<LinkCode>('/api/v1/account/discord-link', {})
      setLink(result)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Discord-Code konnte nicht erstellt werden.')
    } finally {
      setLoading(false)
    }
  }

  const copy = async () => {
    if (!link) return
    try {
      await navigator.clipboard.writeText(link.code)
      setCopied(true)
    } catch {
      setError('Kopieren war nicht möglich. Markiere den Code und kopiere ihn manuell.')
    }
  }

  return (
    <section className="card guide-section discord-link-panel" aria-labelledby="discord-link-title">
      <h2 id="discord-link-title">Discord mit deinem Gildenkonto verbinden</h2>
      {!player
        ? <p className="muted">Melde dich an, um dein Discord-Konto sicher zu verknüpfen und Ersatzanfragen direkt in Discord zu beantworten.</p>
        : <>
            <p>Mit der Verknüpfung kann der Raidmanager dir Ersatzanfragen per Direktnachricht schicken. Du kannst sie dort annehmen oder ablehnen. Dein Discord-Konto wird nur mit deinem aktiven Website-Konto verbunden.</p>
            <button type="button" className="primary-action" disabled={loading} onClick={() => void createCode()}>
              {loading ? 'Erstelle Code…' : 'Einmaligen Verknüpfungscode erstellen'}
            </button>
            {error && <ErrorMessage>{error}</ErrorMessage>}
            {link && <div className="discord-link-code" aria-live="polite">
              <p><strong>Dein einmaliger Code</strong></p>
              <code>{link.code}</code>
              <button type="button" onClick={() => void copy()}>{copied ? 'Kopiert' : 'Code kopieren'}</button>
              <p className="muted">Gültig bis {new Date(link.expires_at).toLocaleString('de-DE')}. Der Code kann nur einmal verwendet werden.</p>
              <ol>
                <li>Öffne unseren Discord-Server.</li>
                <li>Gib den Slash-Befehl /link ein und füge den Code in das Feld code ein.</li>
                <li>Bestätige den Befehl. Danach erhältst du Ersatzanfragen direkt per Discord.</li>
              </ol>
            </div>}
          </>}
    </section>
  )
}
