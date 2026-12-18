export type BadgeTone = 'success' | 'warning' | 'danger' | 'info' | 'neutral'

const TONE_ICONS: Record<BadgeTone, string> = {
  success: '✓',
  warning: '◔',
  danger: '!',
  info: '●',
  neutral: '○',
}

export function StatusBadge({ label, tone = 'neutral' }: { label: string; tone?: BadgeTone }) {
  return (
    <span className={`ps-badge ps-badge-${tone}`}>
      <span aria-hidden="true">{TONE_ICONS[tone]}</span>
      <span>{label}</span>
    </span>
  )
}
