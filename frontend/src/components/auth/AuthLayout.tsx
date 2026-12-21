import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { PaySplitLogo } from '../landing/PublicHeader'

export interface AuthLayoutProps {
  title: string
  subtitle: string
  children: ReactNode
  footer?: ReactNode
}

export function AuthLayout({ title, subtitle, children, footer }: AuthLayoutProps) {
  return (
    <div
      style={{
        minHeight: '100vh',
        display: 'flex',
        flexDirection: 'column',
        background: '#ffffff',
      }}
    >
      <header
        style={{
          background: '#ffffff',
          borderBottom: '1px solid var(--color-gray-150)',
          height: '64px',
          display: 'flex',
          alignItems: 'center',
          padding: '0 1.5rem',
        }}
      >
        <Link to="/" className="ps-brand">
          <PaySplitLogo size={26} />
          <span>Paysplit</span>
        </Link>
      </header>

      <main
        id="main-content"
        style={{
          flex: 1,
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          padding: '2rem 1rem',
        }}
      >
        <div
          style={{
            width: '100%',
            maxWidth: '400px',
            padding: '1rem',
          }}
        >
          <div style={{ textAlign: 'center', marginBottom: '1.5rem' }}>
            <h1 style={{ margin: 0, fontSize: '1.5rem', fontWeight: 700, color: 'var(--color-blue-850)' }}>{title}</h1>
            <p style={{ margin: '0.375rem 0 0', fontSize: '0.9375rem', color: 'var(--color-gray-600)' }}>{subtitle}</p>
          </div>
          {children}
          {footer ? (
            <div style={{ marginTop: '1.25rem', textAlign: 'center', fontSize: '0.875rem', color: 'var(--color-gray-700)' }}>
              {footer}
            </div>
          ) : null}
        </div>
      </main>

      <footer
        style={{
          padding: '1rem 1.5rem',
          borderTop: '1px solid var(--color-gray-150)',
          background: '#ffffff',
          display: 'flex',
          justifyContent: 'space-between',
          flexWrap: 'wrap',
          gap: '0.5rem',
          fontSize: '0.8125rem',
          color: 'var(--color-gray-700)',
        }}
      >
        <span>Paysplit 2026</span>
        <span>Automated salary partitioning (Sandbox)</span>
      </footer>
    </div>
  )
}
