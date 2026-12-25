export type Theme = 'system' | 'light' | 'dark'

export type UpdateInfo = {
  current: string
  commit?: string
  date?: string
  latest?: string
  source?: string
  available: boolean
}

export interface Preferences {
  autostart: boolean
  autostartPrompted?: boolean
  updateChannel?: 'stable' | 'prerelease'
  updateSources?: string[]
  hidden: boolean
  hideOnClose: boolean
  notifications: boolean
  tray: boolean
}

export function availablePreferences(p: Preferences): Preferences {
  return p.tray ? p : { ...p, hidden: false, hideOnClose: false }
}

export function readTheme(): Theme {
  try {
    const saved = localStorage.getItem('cover-theme')
    if (saved === 'light' || saved === 'dark') return saved
  } catch {
    // Storage may be unavailable in a restricted WebView.
  }
  return 'system'
}

export function bindDesktopEvents(
  target: EventTarget,
  navigate: (page: number) => void,
  report: (message: string) => void,
  refresh: () => void = () => {},
) {
  function page(event: Event) {
    const { detail } = event as CustomEvent
    if ([0, 1, 2, 3].includes(detail)) {
      navigate(detail)
      refresh()
    }
  }
  function error(event: Event) {
    const { detail } = event as CustomEvent
    if (typeof detail === 'string' && detail.trim()) report(detail)
  }
  function changed() {
    refresh()
  }
  target.addEventListener('cover-page', page)
  target.addEventListener('cover-error', error)
  target.addEventListener('cover-refresh', changed)
  return () => {
    target.removeEventListener('cover-page', page)
    target.removeEventListener('cover-error', error)
    target.removeEventListener('cover-refresh', changed)
  }
}