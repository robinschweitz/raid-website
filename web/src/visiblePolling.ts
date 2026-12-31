import { useEffect } from 'react'

// Runs task now, again every intervalMs, and when the tab becomes visible again.
// Hidden tabs do not poll.
export function useVisiblePolling(task: () => Promise<void>, intervalMs: number, enabled = true) {
  useEffect(() => {
    if (!enabled) return
    const run = () => { if (!document.hidden) void task() }
    run()
    const poll = window.setInterval(run, intervalMs)
    document.addEventListener('visibilitychange', run)
    return () => {
      window.clearInterval(poll)
      document.removeEventListener('visibilitychange', run)
    }
  }, [task, intervalMs, enabled])
}
