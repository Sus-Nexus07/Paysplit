import { useState, type ReactNode } from 'react'
import { Link, NavLink, useNavigate } from 'react-router-dom'
import { useAuth } from '../../auth/auth-context'
import { Button } from './Button'

export interface BreadcrumbItem {
  label: string
  to?: string
}

export interface AppShellProps {
  title: string
  breadcrumbs?: BreadcrumbItem[]
  headerActions?: ReactNode
  children: ReactNode
}

const NAV_ITEMS = [
  { label: 'Dashboard', to: '/dashboard' },
  { label: 'Transactions', to: '/transactions' },
  { label: 'Wallets', to: '/wallets' },
  { label: 'Beneficiaries', to: '/beneficiaries' },
  { label: 'Split Rules', to: '/rules' },
]

export function AppShell({ title, breadcrumbs, headerActions, children }: AppShellProps) {
  const { user, signOut } = useAuth()
  const navigate = useNavigate()
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false)

  const displayName =
    (typeof user?.user_metadata?.full_name === 'string' && user.user_metadata.full_name) ||
    user?.email?.split('@')[0] ||
    'Account'

  async function handleSignOut() {
    await signOut()
    navigate('/signin', { replace: true })
  }

  return (
    <div className="ps-shell">
      <header className="ps-topbar">
        <div className="ps-topbar-inner">
          <Link to="/dashboard" className="ps-brand">
            <span
              aria-hidden="true"
              style={{
                width: '28px',
                height: '28px',
                borderRadius: '9999px',
                background: 'linear-gradient(135deg, #33A7F5 0%, #1F6493 100%)',
                display: 'inline-flex',
                alignItems: 'center',
                justifyContent: 'center',
                color: '#fff',
                fontSize: '0.875rem',
                fontWeight: 800,
              }}
            >
              P
            </span>
            <span>Paysplit</span>
          </Link>

          <nav className="ps-nav" aria-label="Main navigation">
            {NAV_ITEMS.map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
                className={({ isActive }) => `ps-nav-link ${isActive ? 'active' : ''}`}
              >
                {item.label}
              </NavLink>
            ))}
          </nav>

          <div className="ps-topbar-actions">
            <Link to="/notifications" className="ps-icon-btn" aria-label="Notifications (coming soon)">
              🔔
            </Link>
            <Link
              to="/onboarding/profile"
              className="ps-btn ps-btn-outline ps-btn-sm"
              aria-label="Profile and onboarding"
            >
              {displayName}
            </Link>
            <Button variant="ghost" size="sm" onClick={handleSignOut}>
              Sign out
            </Button>
            <button
              type="button"
              className="ps-icon-btn ps-mobile-menu-btn"
              aria-expanded={mobileMenuOpen}
              aria-label="Toggle navigation menu"
              onClick={() => setMobileMenuOpen((v) => !v)}
            >
              ☰
            </button>
          </div>
        </div>

        <nav className={`ps-mobile-nav ${mobileMenuOpen ? 'open' : ''}`} aria-label="Mobile navigation">
          {NAV_ITEMS.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              onClick={() => setMobileMenuOpen(false)}
              className={({ isActive }) => `ps-nav-link ${isActive ? 'active' : ''}`}
              style={{ height: '40px', borderBottomWidth: '1px' }}
            >
              {item.label}
            </NavLink>
          ))}
        </nav>
      </header>

      <main className="ps-main" id="main-content">
        <div
          style={{
            display: 'flex',
            flexWrap: 'wrap',
            alignItems: 'center',
            justifyContent: 'space-between',
            gap: '1rem',
            marginBottom: '1.25rem',
          }}
        >
          <div>
            <h1 style={{ margin: 0, fontSize: '1.5rem', color: 'var(--color-blue-850)' }}>{title}</h1>
            {breadcrumbs && breadcrumbs.length > 0 ? (
              <nav aria-label="Breadcrumb" style={{ marginTop: '0.25rem', fontSize: '0.875rem', color: 'var(--color-gray-600)' }}>
                {breadcrumbs.map((b, idx) => (
                  <span key={b.label}>
                    {idx > 0 ? ' / ' : null}
                    {b.to ? <Link to={b.to}>{b.label}</Link> : <span>{b.label}</span>}
                  </span>
                ))}
              </nav>
            ) : null}
          </div>
          {headerActions ? <div style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }}>{headerActions}</div> : null}
        </div>

        {children}
      </main>
    </div>
  )
}
