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

            <div className="ps-landing-nav-links">
              <a href="#about" className="ps-landing-nav-link">
                About
              </a>
              <a href="#features" className="ps-landing-nav-link">
                Features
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
            <a href="#features" className="ps-landing-nav-link" onClick={() => setMobileMenuOpen(false)}>
              Features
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
          <div style={{ display: 'flex', flexDirection: 'column', gap: '1.25rem' }}>
            <div style={{ display: 'inline-flex', alignSelf: 'flex-start' }}>
              <span
                style={{
                  fontSize: '0.75rem',
                  fontWeight: 600,
                  padding: '0.25rem 0.625rem',
                  borderRadius: '9999px',
                  background: 'rgba(51, 167, 245, 0.16)',
                  color: '#c2e5fc',
                  border: '1px solid rgba(51, 167, 245, 0.35)',
                }}
              >
                Sandbox Preview · NGN Salary Splitting
              </span>
            </div>

            <h1 id="landing-hero-heading" style={{ margin: 0, fontSize: 'clamp(2rem, 4vw, 3rem)', lineHeight: 1.12, color: '#ffffff' }}>
              We automate salary partitions that ignite financial clarity.
            </h1>

            <p style={{ margin: 0, fontSize: '1.0625rem', color: '#cbd5e1', maxWidth: '52ch' }}>
              Route every NGN salary deposit into goal wallets and bank beneficiaries using priority-ordered fixed and percentage rules—backed by an immutable double-entry ledger. Sandbox environment only.
            </p>

            <div style={{ display: 'flex', gap: '0.75rem', flexWrap: 'wrap', alignItems: 'center' }}>
              {isAuthenticated ? (
                <Link to="/dashboard" className="ps-btn ps-btn-primary ps-btn-md">
                  Go to dashboard →
                </Link>
              ) : (
                <>
                  <Link to="/signup" className="ps-btn ps-btn-primary ps-btn-md">
                    Get Started →
                  </Link>
                  <Link
                    to="/signin"
                    className="ps-btn ps-btn-outline ps-btn-md"
                    style={{ color: '#ffffff', borderColor: 'rgba(255,255,255,0.3)', background: 'transparent' }}
                  >
                    Login
                  </Link>
                </>
              )}
            </div>

            <div style={{ display: 'flex', gap: '0.75rem', flexWrap: 'wrap', marginTop: '0.25rem' }} aria-label="Mobile apps coming soon">
              <span className="ps-store-pill">App Store · Coming soon</span>
              <span className="ps-store-pill">Google Play · Coming soon</span>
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
