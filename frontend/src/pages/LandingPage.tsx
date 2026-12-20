import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useAuth } from '../auth/auth-context'
import { HeroPreview } from '../components/landing/HeroPreview'

export default function LandingPage() {
  const { session, isEmailVerified } = useAuth()
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false)
  const isAuthenticated = Boolean(session && isEmailVerified)

  return (
    <div className="ps-landing">
      <a href="#landing-main" className="ps-skip-link">
        Skip to main content
      </a>

      <div className="ps-landing-hero-wrap">
        <header>
          <nav className="ps-landing-nav" aria-label="Primary">
            <Link to="/" className="ps-brand" style={{ color: '#ffffff' }}>
              <svg
                aria-hidden="true"
                width="30"
                height="30"
                viewBox="0 0 32 32"
                fill="none"
                xmlns="http://www.w3.org/2000/svg"
              >
                <defs>
                  <mask id="ps-split-circle-mask">
                    <circle cx="16" cy="16" r="16" fill="#ffffff" />
                    <path d="M2 27L27 2L30 5L5 30Z" fill="#000000" />
                  </mask>
                </defs>
                <circle cx="16" cy="16" r="16" fill="#33A7F5" mask="url(#ps-split-circle-mask)" />
              </svg>
              <span>Paysplit</span>
            </Link>

            <div className="ps-landing-nav-links">
              <a href="#about" className="ps-landing-nav-link">
                About
              </a>
              <a href="#contact" className="ps-landing-nav-link">
                Contact
              </a>
            </div>

            <div className="ps-landing-nav-desktop-cta" style={{ display: 'flex', alignItems: 'center', gap: '0.75rem' }}>
              {isAuthenticated ? (
                <Link to="/dashboard" className="ps-btn ps-btn-primary ps-btn-md">
                  Go to dashboard →
                </Link>
              ) : (
                <>
                  <Link to="/signin" className="ps-landing-nav-link" style={{ padding: '0.5rem 0.75rem' }}>
                    Login →
                  </Link>
                  <Link to="/signup" className="ps-btn ps-btn-primary ps-btn-md">
                    Get Started →
                  </Link>
                </>
              )}
            </div>

            <button
              type="button"
              className="ps-icon-btn ps-mobile-menu-btn"
              aria-expanded={mobileMenuOpen}
              aria-label="Toggle navigation menu"
              onClick={() => setMobileMenuOpen((v) => !v)}
              style={{ color: '#ffffff', borderColor: 'rgba(255,255,255,0.25)', background: 'transparent' }}
            >
              ☰
            </button>
          </nav>

          <div className={`ps-landing-mobile-panel ${mobileMenuOpen ? 'open' : ''}`}>
            <a href="#about" className="ps-landing-nav-link" onClick={() => setMobileMenuOpen(false)}>
              About
            </a>
            <a href="#contact" className="ps-landing-nav-link" onClick={() => setMobileMenuOpen(false)}>
              Contact
            </a>
            {isAuthenticated ? (
              <Link to="/dashboard" className="ps-btn ps-btn-primary ps-btn-md" onClick={() => setMobileMenuOpen(false)}>
                Go to dashboard →
              </Link>
            ) : (
              <div style={{ display: 'flex', gap: '0.75rem', flexWrap: 'wrap' }}>
                <Link to="/signin" className="ps-btn ps-btn-outline ps-btn-md" onClick={() => setMobileMenuOpen(false)}>
                  Login →
                </Link>
                <Link to="/signup" className="ps-btn ps-btn-primary ps-btn-md" onClick={() => setMobileMenuOpen(false)}>
                  Get Started →
                </Link>
              </div>
            )}
          </div>
        </header>

        <section className="ps-landing-hero" aria-labelledby="landing-hero-heading">
          <div className="ps-landing-hero-copy" style={{ display: 'flex', flexDirection: 'column', gap: '1.75rem' }}>
            <h1
              id="landing-hero-heading"
              style={{
                margin: 0,
                fontSize: 'clamp(2.25rem, 4.1vw, 3.35rem)',
                fontWeight: 400,
                lineHeight: 1.08,
                letterSpacing: '-0.025em',
                color: '#ffffff',
              }}
            >
              We automate{' '}
              <br />
              salary partitions{' '}
              <br />
              that ignite{' '}
              <br />
              financial clarity.
            </h1>

            <div style={{ display: 'flex', gap: '0.875rem', flexWrap: 'wrap' }} aria-label="Mobile apps coming soon">
              <span className="ps-store-pill" title="Mobile app coming soon" aria-label="App Store — Coming soon">
                <svg aria-hidden="true" width="18" height="20" viewBox="0 0 18 20" fill="currentColor">
                  <path d="M14.9 10.6c0-2.1 1.7-3.1 1.8-3.2-1-1.4-2.5-1.6-3-1.7-1.3-.1-2.5.8-3.1.8-.7 0-1.7-.8-2.8-.7-1.4 0-2.7.8-3.5 2.1-1.5 2.6-.4 6.5 1.1 8.6.7 1 1.6 2.2 2.7 2.1 1.1 0 1.5-.7 2.8-.7 1.3 0 1.7.7 2.8.7 1.2 0 1.9-1 2.6-2.1.8-1.2 1.2-2.4 1.2-2.4-.1 0-2.6-1-2.6-3.5zM12.8 4.2c.6-.7 1-1.7.9-2.7-.9 0-2 .6-2.6 1.3-.5.6-1 1.6-.9 2.6 1 .1 2-.5 2.6-1.2z" />
                </svg>
                <span>
                  <span style={{ display: 'block', fontSize: '0.625rem', color: '#94a3b8' }}>Coming soon</span>
                  <strong style={{ fontWeight: 600 }}>App Store</strong>
                </span>
              </span>
              <span className="ps-store-pill" title="Mobile app coming soon" aria-label="Google Play — Coming soon">
                <svg aria-hidden="true" width="18" height="20" viewBox="0 0 18 20" fill="none">
                  <path d="M1.5 1.6C1.2 1.9 1 2.4 1 3v14c0 .6.2 1.1.5 1.4l.1.1 7.8-7.8v-.2L1.6 1.5l-.1.1z" fill="#33A7F5" />
                  <path d="M12 13.1l-2.6-2.6v-.2L12 7.7l.1.1 3.1 1.7c.9.5.9 1.3 0 1.8l-3.1 1.7-.1.1z" fill="#FBBF24" />
                  <path d="M12.1 13L9.4 10.4 1.5 18.3c.3.3.8.3 1.4 0l9.2-5.3z" fill="#F87171" />
                  <path d="M12.1 7L2.9 1.7c-.6-.3-1.1-.3-1.4 0l7.9 7.9L12.1 7z" fill="#34D399" />
                </svg>
                <span>
                  <span style={{ display: 'block', fontSize: '0.625rem', color: '#94a3b8' }}>Coming soon</span>
                  <strong style={{ fontWeight: 600 }}>Google Play</strong>
                </span>
              </span>
            </div>
          </div>

          <HeroPreview />
        </section>
      </div>

      <main id="landing-main">
        <section id="features" className="ps-landing-section" aria-labelledby="features-heading">
          <h2 id="features-heading" style={{ margin: '0 0 0.5rem', fontSize: '1.75rem', color: 'var(--color-blue-850)' }}>
            Built for predictable payday routing
          </h2>
          <p className="ps-field-hint" style={{ margin: '0 0 1.5rem', fontSize: '1rem' }}>
            Every rule, transfer, and balance is tracked in integer kobo and verified by reconciliation.
          </p>

          <div className="ps-grid-3">
            <article className="ps-card">
              <h3 style={{ margin: '0 0 0.5rem', fontSize: '1.0625rem', color: 'var(--color-blue-850)' }}>
                Priority Fixed &amp; Percentage Rules
              </h3>
              <p style={{ margin: 0, color: 'var(--color-gray-700)', fontSize: '0.9375rem' }}>
                Order allocations by priority (1–10). Percentage rules compute in basis points against gross salary with deterministic floor rounding and per-rule skip tracking.
              </p>
            </article>

            <article className="ps-card">
              <h3 style={{ margin: '0 0 0.5rem', fontSize: '1.0625rem', color: 'var(--color-blue-850)' }}>
                Goal Wallets &amp; Beneficiaries
              </h3>
              <p style={{ margin: 0, color: 'var(--color-gray-700)', fontSize: '0.9375rem' }}>
                Partition savings into dedicated goal wallets or send payouts to verified bank beneficiaries. Move wallet funds back to Main anytime.
              </p>
            </article>

            <article className="ps-card">
              <h3 style={{ margin: '0 0 0.5rem', fontSize: '1.0625rem', color: 'var(--color-blue-850)' }}>
                Auditable Double-Entry Ledger
              </h3>
              <p style={{ margin: 0, color: 'var(--color-gray-700)', fontSize: '0.9375rem' }}>
                Every deposit, allocation, transfer reservation, reversal, and fee posts balanced immutable ledger entries with printable receipts and CSV statements.
              </p>
            </article>
          </div>
        </section>

        <section
          id="about"
          style={{ background: 'var(--color-surface-subtle)', borderTop: '1px solid var(--color-gray-150)', borderBottom: '1px solid var(--color-gray-150)' }}
          aria-labelledby="about-heading"
        >
          <div className="ps-landing-section">
            <h2 id="about-heading" style={{ margin: '0 0 0.5rem', fontSize: '1.75rem', color: 'var(--color-blue-850)' }}>
              How PaySplit works
            </h2>
            <p className="ps-field-hint" style={{ margin: '0 0 1.5rem', fontSize: '1rem' }}>
              Three steps from onboarding to automated payday splits in sandbox mode.
            </p>

            <div className="ps-grid-3">
              <div className="ps-card">
                <strong style={{ color: 'var(--color-blue-700)' }}>1. Verify &amp; Provision</strong>
                <p style={{ margin: '0.5rem 0 0', color: 'var(--color-gray-700)', fontSize: '0.9375rem' }}>
                  Complete KYC verification (BVN/NIN handled strictly in memory) and provision your dedicated salary virtual account.
                </p>
              </div>
              <div className="ps-card">
                <strong style={{ color: 'var(--color-blue-700)' }}>2. Configure Split Rules</strong>
                <p style={{ margin: '0.5rem 0 0', color: 'var(--color-gray-700)', fontSize: '0.9375rem' }}>
                  Create goal wallets and bank beneficiaries, then assign one fixed or percentage split rule per destination.
                </p>
              </div>
              <div className="ps-card">
                <strong style={{ color: 'var(--color-blue-700)' }}>3. Automatic or Run Now</strong>
                <p style={{ margin: '0.5rem 0 0', color: 'var(--color-gray-700)', fontSize: '0.9375rem' }}>
                  Confirmed salary deposits split automatically—or preview expected allocations and trigger Run Now with idempotency protection.
                </p>
              </div>
            </div>
          </div>
        </section>

        <section id="contact" className="ps-landing-section" aria-labelledby="contact-heading">
          <div className="ps-card" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '1rem' }}>
            <div>
              <h2 id="contact-heading" style={{ margin: '0 0 0.35rem', fontSize: '1.375rem', color: 'var(--color-blue-850)' }}>
                Explore the source &amp; API documentation
              </h2>
              <p style={{ margin: 0, color: 'var(--color-gray-700)', fontSize: '0.9375rem' }}>
                PaySplit is a sandbox demonstration project. Inspect the full Go + React codebase and OpenAPI specification on GitHub.
              </p>
            </div>
            <div style={{ display: 'flex', gap: '0.75rem', flexWrap: 'wrap' }}>
              <a
                href="https://github.com/Sus-Nexus07/Paysplit"
                target="_blank"
                rel="noreferrer"
                className="ps-btn ps-btn-outline ps-btn-md"
              >
                GitHub Repository
              </a>
              <Link to={isAuthenticated ? '/dashboard' : '/signup'} className="ps-btn ps-btn-primary ps-btn-md">
                {isAuthenticated ? 'Go to dashboard →' : 'Get Started →'}
              </Link>
            </div>
          </div>
        </section>
      </main>

      <footer
        style={{
          marginTop: 'auto',
          background: '#071826',
          color: '#cbd5e1',
          padding: '1.75rem 1rem',
          fontSize: '0.875rem',
        }}
      >
        <div
          style={{
            maxWidth: '1200px',
            margin: '0 auto',
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
            flexWrap: 'wrap',
            gap: '1rem',
          }}
        >
          <span>PaySplit · Sandbox Environment (No real-money transfers) · MIT License</span>
          <div style={{ display: 'flex', gap: '1.25rem' }}>
            <a href="#about" style={{ color: '#c2e5fc' }}>
              About
            </a>
            <a href="#contact" style={{ color: '#c2e5fc' }}>
              Contact
            </a>
            <Link to={isAuthenticated ? '/dashboard' : '/signin'} style={{ color: '#c2e5fc' }}>
              {isAuthenticated ? 'Dashboard' : 'Login'}
            </Link>
          </div>
        </div>
      </footer>
    </div>
  )
}
