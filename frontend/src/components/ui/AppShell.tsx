import { useEffect, useState, type ReactNode } from 'react'
import { Link, NavLink, useNavigate } from 'react-router-dom'
import { useAuth } from '../../auth/auth-context'
import { Button } from './Button'
import { SignOutModal } from './SignOutModal'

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

const BASE_NAV_ITEMS = [
  { label: 'Dashboard', to: '/dashboard' },
  { label: 'Transactions', to: '/transactions' },
  { label: 'Wallets', to: '/wallets' },
  { label: 'Beneficiaries', to: '/beneficiaries' },
  { label: 'Split Rules', to: '/rules' },
  { label: 'Splits', to: '/splits' },
]

export function AppShell({ title, breadcrumbs, headerActions, children }: AppShellProps) {
  const { user, apiClient, signOut } = useAuth()
  const navigate = useNavigate()
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false)
  const [signOutOpen, setSignOutOpen] = useState(false)
  const [signingOut, setSigningOut] = useState(false)
  const [unreadCount, setUnreadCount] = useState(0)
  const [isAdmin, setIsAdmin] = useState(false)

  const displayName =
    (typeof user?.user_metadata?.full_name === 'string' && user.user_metadata.full_name) ||
    user?.email?.split('@')[0] ||
    'Account'

  useEffect(() => {
    let active = true
    Promise.allSettled([apiClient.listNotifications(20, 0), apiClient.getMe()]).then(([notifRes, meRes]) => {
      if (!active) return
      if (notifRes.status === 'fulfilled') {
        const list = Array.isArray(notifRes.value?.notifications) ? notifRes.value.notifications : []
        setUnreadCount(list.filter((n) => !n.IsRead).length)
      }
      if (meRes.status === 'fulfilled') {
        setIsAdmin(meRes.value?.profile?.role === 'admin')
      }
    })
    return () => {
      active = false
    }
  }, [apiClient])

  async function confirmSignOut() {
    setSigningOut(true)
    try {
      await signOut()
      navigate('/signin', { replace: true })
    } finally {
      setSigningOut(false)
      setSignOutOpen(false)
    }
  }

  const navItems = isAdmin ? [...BASE_NAV_ITEMS, { label: 'Admin', to: '/admin' }] : BASE_NAV_ITEMS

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
            {navItems.map((item) => (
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
            <Link
              to="/notifications"
              className="ps-icon-btn"
              style={{ position: 'relative' }}
              aria-label={unreadCount > 0 ? `Notifications (${unreadCount} unread)` : 'Notifications'}
            >
              <span aria-hidden="true">🔔</span>
              {unreadCount > 0 ? (
                <span
                  style={{
                    position: 'absolute',
                    top: '-4px',
                    right: '-4px',
                    minWidth: '18px',
                    height: '18px',
                    borderRadius: '9999px',
                    backgroundColor: 'var(--color-danger)',
                    color: '#fff',
                    fontSize: '0.6875rem',
                    fontWeight: 700,
                    display: 'inline-flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    padding: '0 4px',
                  }}
                >
                  {unreadCount > 99 ? '99+' : unreadCount}
                </span>
              ) : null}
            </Link>
            <Link
              to="/settings"
              className="ps-btn ps-btn-outline ps-btn-sm"
              aria-label="Profile and settings"
            >
              {displayName}
            </Link>
            <Button variant="ghost" size="sm" onClick={() => setSignOutOpen(true)}>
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
          {navItems.map((item) => (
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

      <SignOutModal
        open={signOutOpen}
        busy={signingOut}
        onCancel={() => setSignOutOpen(false)}
        onConfirm={() => void confirmSignOut()}
      />
    </div>
  )
}
