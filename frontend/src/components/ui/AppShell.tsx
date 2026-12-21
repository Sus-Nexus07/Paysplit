import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Link, NavLink, useNavigate } from 'react-router-dom'
import type { MeResponse } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { PaySplitLogo } from '../landing/PublicHeader'
import { Button } from './Button'
import { BellIcon, CopyIcon, HistoryIcon, HomeIcon, PlusIcon, RulesIcon, SearchIcon, WalletIcon } from './Icons'
import { SignOutModal } from './SignOutModal'
import { useToast } from './toast-context'

export interface BreadcrumbItem {
  label: string
  to?: string
}

export interface AppShellProps {
  title: string
  breadcrumbs?: BreadcrumbItem[]
  headerActions?: ReactNode
  hidePageHeader?: boolean
  children: ReactNode
}

const BASE_NAV_ITEMS = [
  { label: 'Dashboard', to: '/dashboard' },
  { label: 'Transactions', to: '/transactions' },
  { label: 'My Wallet', to: '/wallets' },
  { label: 'Split Rules', to: '/rules' },
]

export function AppShell({ title, breadcrumbs, headerActions, hidePageHeader, children }: AppShellProps) {
  const { user, apiClient, signOut } = useAuth()
  const { showToast } = useToast()
  const navigate = useNavigate()
  const [popoverOpen, setPopoverOpen] = useState(false)
  const [signOutOpen, setSignOutOpen] = useState(false)
  const [signingOut, setSigningOut] = useState(false)
  const [unreadCount, setUnreadCount] = useState(0)
  const [me, setMe] = useState<MeResponse | null>(null)
  const popoverRef = useRef<HTMLDivElement | null>(null)
  const profileBtnRef = useRef<HTMLButtonElement | null>(null)

  const fullName =
    me?.profile?.full_name ||
    (typeof user?.user_metadata?.full_name === 'string' && user.user_metadata.full_name) ||
    user?.email?.split('@')[0] ||
    'Account'
  const firstName = fullName.split(' ')[0] || 'Account'
  const isAdmin = me?.profile?.role === 'admin'
  const kycApproved = me?.profile?.kyc_status === 'approved' || me?.profile?.kyc_status === 'verified'
  const tierLabel = kycApproved ? 'Tier 2' : 'Tier 1'

  useEffect(() => {
    let active = true
    Promise.allSettled([apiClient.listNotifications(20, 0), apiClient.getMe()]).then(([notifRes, meRes]) => {
      if (!active) return
      if (notifRes.status === 'fulfilled') {
        const list = Array.isArray(notifRes.value?.notifications) ? notifRes.value.notifications : []
        setUnreadCount(list.filter((n) => !n.IsRead).length)
      }
      if (meRes.status === 'fulfilled') {
        setMe(meRes.value)
      }
    })
    return () => {
      active = false
    }
  }, [apiClient])

  useEffect(() => {
    if (!popoverOpen) return
    const handleKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setPopoverOpen(false)
        profileBtnRef.current?.focus()
      }
    }
    const handleClick = (e: MouseEvent) => {
      if (
        popoverRef.current &&
        !popoverRef.current.contains(e.target as Node) &&
        profileBtnRef.current &&
        !profileBtnRef.current.contains(e.target as Node)
      ) {
        setPopoverOpen(false)
      }
    }
    window.addEventListener('keydown', handleKey)
    window.addEventListener('mousedown', handleClick)
    return () => {
      window.removeEventListener('keydown', handleKey)
      window.removeEventListener('mousedown', handleClick)
    }
  }, [popoverOpen])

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

  async function copyAccount(acct: string) {
    try {
      await navigator.clipboard.writeText(acct)
      showToast('Account number copied.', 'success')
    } catch {
      showToast('Could not copy automatically.', 'warning')
    }
  }

  const navItems = isAdmin ? [...BASE_NAV_ITEMS, { label: 'Admin', to: '/admin' }] : BASE_NAV_ITEMS
  const salaryAcct = me?.salary_account

  return (
    <div className="ps-shell">
      <a href="#main-content" className="ps-skip-link">
        Skip to main content
      </a>

      <header className="ps-topbar">
        <div className="ps-topbar-inner">
          <Link to="/dashboard" className="ps-brand">
            <PaySplitLogo size={26} />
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

          <div className="ps-topbar-actions" style={{ position: 'relative' }}>
            <Link to="/transactions" className="ps-icon-btn ps-desktop-only" aria-label="Search transactions">
              <SearchIcon size={17} />
            </Link>

            <Link
              to="/notifications"
              className="ps-icon-btn"
              style={{ position: 'relative' }}
            >
              <BellIcon size={17} />
              <span className="sr-only">Notifications</span>
              {unreadCount > 0 ? (
                <span className="ps-notif-badge">
                  {unreadCount > 99 ? '99+' : unreadCount}
                  <span className="sr-only"> unread</span>
                </span>
              ) : null}
            </Link>

            <button
              ref={profileBtnRef}
              type="button"
              className="ps-profile-pill"
              aria-expanded={popoverOpen}
              aria-haspopup="dialog"
              onClick={() => setPopoverOpen((v) => !v)}
            >
              <span className="ps-avatar-circle" aria-hidden="true">
                {firstName.slice(0, 1).toUpperCase()}
              </span>
              <span className="ps-desktop-only">{firstName}</span>
              <span className="sr-only">Account and salary details</span>
            </button>

            {popoverOpen ? (
              <div
                ref={popoverRef}
                role="dialog"
                aria-label="Account details"
                className="ps-profile-popover"
              >
                <div className="ps-popover-head">
                  <div style={{ display: 'flex', alignItems: 'center', gap: '0.65rem' }}>
                    <span className="ps-avatar-circle ps-avatar-lg" aria-hidden="true">
                      {firstName.slice(0, 1).toUpperCase()}
                    </span>
                    <div>
                      <div style={{ fontWeight: 700, fontSize: '0.9375rem', color: 'var(--color-gray-850)' }}>{fullName}</div>
                      <div style={{ fontSize: '0.75rem', color: 'var(--color-gray-600)' }}>{tierLabel}</div>
                    </div>
                  </div>
                  <button
                    type="button"
                    className="ps-icon-btn"
                    style={{ width: '32px', height: '32px', border: 'none' }}
                    aria-label="Close account popover"
                    onClick={() => setPopoverOpen(false)}
                  >
                    ✕
                  </button>
                </div>

                <div className="ps-popover-body">
                  {salaryAcct?.account_number ? (
                    <>
                      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: '0.5rem' }}>
                        <div>
                          <div className="ps-popover-label">Account Number:</div>
                          <div className="ps-popover-acct">{salaryAcct.account_number}</div>
                        </div>
                        <button
                          type="button"
                          className="ps-icon-btn"
                          style={{ color: 'var(--color-green-700)', borderColor: 'var(--color-green-50)', background: 'var(--color-green-50)' }}
                          aria-label="Copy salary account number"
                          onClick={() => void copyAccount(salaryAcct.account_number)}
                        >
                          <CopyIcon size={15} />
                        </button>
                      </div>
                      <div>
                        <div className="ps-popover-label">Account Name:</div>
                        <div className="ps-popover-val">{salaryAcct.account_name || fullName}</div>
                      </div>
                      <div>
                        <div className="ps-popover-label">Bank Name:</div>
                        <div className="ps-popover-val">{salaryAcct.bank_name}</div>
                      </div>
                    </>
                  ) : (
                    <div style={{ fontSize: '0.8125rem', color: 'var(--color-gray-700)' }}>
                      Salary account not provisioned yet.{' '}
                      <Link to="/onboarding/kyc" onClick={() => setPopoverOpen(false)}>
                        Complete KYC →
                      </Link>
                    </div>
                  )}
                </div>

                <div className="ps-popover-foot">
                  <Button
                    variant="outline"
                    size="sm"
                    style={{ flex: 1 }}
                    onClick={() => {
                      setPopoverOpen(false)
                      setSignOutOpen(true)
                    }}
                  >
                    Log Out
                  </Button>
                  <Link
                    to="/settings"
                    className="ps-btn ps-btn-primary ps-btn-sm"
                    style={{ flex: 1 }}
                    onClick={() => setPopoverOpen(false)}
                  >
                    View Profile
                  </Link>
                </div>
              </div>
            ) : null}
          </div>
        </div>
      </header>

      <main className="ps-main" id="main-content">
        {!hidePageHeader ? (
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
        ) : null}

        {children}
      </main>

      <nav className="ps-bottom-nav-wrap" aria-label="Mobile bottom navigation">
        <div className="ps-bottom-nav">
          <NavLink to="/dashboard" className={({ isActive }) => `ps-bottom-link ${isActive ? 'active' : ''}`}>
            <HomeIcon size={18} />
            <span>Home</span>
          </NavLink>
          <NavLink to="/transactions" className={({ isActive }) => `ps-bottom-link ${isActive ? 'active' : ''}`}>
            <HistoryIcon size={18} />
            <span>History</span>
          </NavLink>
          <NavLink to="/wallets" className={({ isActive }) => `ps-bottom-link ${isActive ? 'active' : ''}`}>
            <WalletIcon size={18} />
            <span>Wallet</span>
          </NavLink>
          <NavLink to="/rules" className={({ isActive }) => `ps-bottom-link ${isActive ? 'active' : ''}`}>
            <RulesIcon size={18} />
            <span>Split Rules</span>
          </NavLink>
        </div>
        <Link to="/rules/new" className="ps-bottom-fab" aria-label="Create new split rule">
          <PlusIcon size={22} />
        </Link>
      </nav>

      <SignOutModal
        open={signOutOpen}
        busy={signingOut}
        onCancel={() => setSignOutOpen(false)}
        onConfirm={() => void confirmSignOut()}
      />
    </div>
  )
}
