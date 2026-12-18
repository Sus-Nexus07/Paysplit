import type { ReactNode } from 'react'

export interface EmptyStateProps {
  title: string
  description: string
  action?: ReactNode
}

export function EmptyState({ title, description, action }: EmptyStateProps) {
  return (
    <div
      className="ps-card"
      style={{
        textAlign: 'center',
        padding: '2.5rem 1.5rem',
        display: 'flex',
        flexDirection: 'column',
        alignItems: 'center',
        gap: '0.75rem',
      }}
    >
      <div
        aria-hidden="true"
        style={{
          width: '48px',
          height: '48px',
          borderRadius: '9999px',
          background: 'var(--color-blue-50)',
          color: 'var(--color-blue-600)',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          fontSize: '1.25rem',
          fontWeight: 700,
        }}
      >
        ◎
      </div>
      <h3 style={{ margin: 0, fontSize: '1.0625rem', color: 'var(--color-blue-850)' }}>{title}</h3>
      <p style={{ margin: 0, maxWidth: '420px', fontSize: '0.9375rem', color: 'var(--color-gray-700)' }}>{description}</p>
      {action ? <div style={{ marginTop: '0.5rem' }}>{action}</div> : null}
    </div>
  )
}
