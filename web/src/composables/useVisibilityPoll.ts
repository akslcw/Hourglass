import { onMounted, onUnmounted } from 'vue'

/**
 * Runs `fn` on an interval ONLY while the tab is visible.
 * Also re-fires when returning to visible if at least `intervalMs` elapsed.
 */
export function useVisibilityPoll(fn: () => void | Promise<void>, intervalMs: number, immediate = true) {
  let timer: number | null = null
  let lastRun = 0

  const run = () => {
    lastRun = Date.now()
    void fn()
  }

  const start = () => {
    if (timer !== null) return
    timer = window.setInterval(() => {
      if (document.visibilityState === 'visible') {
        run()
      }
    }, intervalMs)
  }

  const stop = () => {
    if (timer !== null) {
      window.clearInterval(timer)
      timer = null
    }
  }

  const onVisChange = () => {
    if (document.visibilityState === 'visible') {
      if (Date.now() - lastRun >= intervalMs) {
        run()
      }
      start()
    } else {
      stop()
    }
  }

  onMounted(() => {
    if (immediate && document.visibilityState === 'visible') {
      run()
    }
    if (document.visibilityState === 'visible') {
      start()
    }
    document.addEventListener('visibilitychange', onVisChange)
  })

  onUnmounted(() => {
    stop()
    document.removeEventListener('visibilitychange', onVisChange)
  })
}
