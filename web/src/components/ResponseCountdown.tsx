import { useEffect, useState } from 'react'

// Shows the time left to answer a replacement request, updated every second.
export function ResponseCountdown({ expiresAt }: { expiresAt: string }) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const clock = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(clock)
  }, [])
  const seconds = Math.max(0, Math.floor((Date.parse(expiresAt) - now) / 1000))
  return <span className="replacement-countdown">Noch {Math.floor(seconds / 60)}:{String(seconds % 60).padStart(2, '0')} Minuten</span>
}
