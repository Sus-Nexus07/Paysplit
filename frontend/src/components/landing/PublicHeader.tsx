import { useEffect, useRef, useState } from 'react'
import { Link, NavLink } from 'react-router-dom'
import { useAuth } from '../../auth/auth-context'

export function PaySplitLogo({ size = 28 }: { size?: number }) {
  return (
    <svg
      aria-hidden="true"
      width={size}
      height={size}
      viewBox="0 0 64 64"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
    >
      <defs>
        <mask id="ps-logo-cut">
          <rect width="64" height="64" fill="#ffffff" />
          <path d="M8 52L52 8L56 12L12 56Z" fill="#000000" />
        </mask>
      </defs>
      <circle cx="32" cy="32" r="28" fill="#33A7F5" mask="url(#ps-logo-cut)" />
    </svg>
  )
}

export function PublicHeader() {
  const { session, isEmailVerified } = useAuth()
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false)
  const toggleBtnRef = useRef<HTMLButtonElement | null>(null)
  const firstMenuLinkRef = useRef<HTMLAnchorElement | null>(null)
  const isAuthenticated = Boolean(session && isEmailVerified)

  useEffect(() => {
    if (!mobileMenuOpen) return
    firstMenuLinkRef.current?.focus()
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setMobileMenuOpen(false)
        toggleBtnRef.current?.focus()
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [mobileMenuOpen])

  const closeMenu = () => {
    setMobileMenuOpen(false)
    toggleBtnRef.current?.focus()
  }

  return (
    <header className="ps-pub-header">
      <nav className="ps-landing-nav" aria-label="Primary">
        <Link to="/" className="ps-brand" style={{ color: '#ffffff' }}>
          <PaySplitLogo size={28} />
          <span>Paysplit</span>
        </Link>

        <div className="ps-landing-nav-links">
          <NavLink to="/about" className={({ isActive }) => `ps-landing-nav-link ${isActive ? 'active' : ''}`}>
            About PaySplit
          </NavLink>
          <NavLink to="/blog" className={({ isActive }) => `ps-landing-nav-link ${isActive ? 'active' : ''}`}>
            Blog
          </NavLink>
          <NavLink to="/contact" className={({ isActive }) => `ps-landing-nav-link ${isActive ? 'active' : ''}`}>
            Contact
          </NavLink>
        </div>

        <div className="ps-landing-nav-desktop-cta">
          {isAuthenticated ? (
            <Link to="/dashboard" className="ps-btn ps-btn-primary ps-btn-md">
              Go to dashboard →
            </Link>
          ) : (
            <>
              <Link to="/signin" className="ps-landing-nav-link ps-landing-login-link">
                Login →
              </Link>
              <Link to="/signup" className="ps-btn ps-btn-primary ps-btn-md">
                Get Started →
              </Link>
            </>
          )}
        </div>

        <button
          ref={toggleBtnRef}
          type="button"
          className="ps-icon-btn ps-mobile-menu-btn"
          aria-expanded={mobileMenuOpen}
          aria-controls="public-mobile-nav"
          aria-label="Toggle navigation menu"
          onClick={() => setMobileMenuOpen((v) => !v)}
          style={{
            color: '#ffffff',
            borderColor: 'rgba(255,255,255,0.22)',
            background: 'rgba(255,255,255,0.06)',
            minWidth: '44px',
            minHeight: '44px',
          }}
        >
          {mobileMenuOpen ? '✕' : '☰'}
        </button>
      </nav>

      {mobileMenuOpen ? (
        <div id="public-mobile-nav" className="ps-landing-mobile-panel open" role="region" aria-label="Mobile navigation">
          <Link ref={firstMenuLinkRef} to="/about" className="ps-landing-nav-link" onClick={closeMenu}>
            About PaySplit
          </Link>
          <Link to="/blog" className="ps-landing-nav-link" onClick={closeMenu}>
            Blog
          </Link>
          <Link to="/contact" className="ps-landing-nav-link" onClick={closeMenu}>
            Contact
          </Link>
          {isAuthenticated ? (
            <Link to="/dashboard" className="ps-btn ps-btn-primary ps-btn-md" onClick={closeMenu}>
              Go to dashboard →
            </Link>
          ) : (
            <div style={{ display: 'flex', gap: '0.75rem', flexWrap: 'wrap', paddingTop: '0.25rem' }}>
              <Link to="/signin" className="ps-btn ps-btn-outline ps-btn-md" onClick={closeMenu} style={{ color: '#ffffff', borderColor: 'rgba(255,255,255,0.3)' }}>
                Login →
              </Link>
              <Link to="/signup" className="ps-btn ps-btn-primary ps-btn-md" onClick={closeMenu}>
                Get Started →
              </Link>
            </div>
          )}
        </div>
      ) : null}
    </header>
  )
}
