import { Link } from 'react-router-dom'
import { PublicHeader } from '../../components/landing/PublicHeader'

export function AboutPage() {
  return (
    <div className="ps-landing-single">
      <a href="#about-main" className="ps-skip-link">
        Skip to main content
      </a>
      <PublicHeader />
      <main id="about-main" className="ps-pub-page-main">
        <div className="ps-pub-card">
          <span className="ps-badge ps-badge-info" style={{ marginBottom: '0.75rem' }}>
            Sandbox Environment
          </span>
          <h1 style={{ margin: '0 0 0.75rem', fontSize: '2rem', color: '#ffffff' }}>About PaySplit</h1>
          <p style={{ margin: '0 0 1rem', color: '#cbd5e1', lineHeight: 1.65 }}>
            PaySplit automates NGN salary splitting into dedicated goal wallets and bank beneficiaries using fixed-amount
            and percentage rules, backed by an auditable double-entry ledger in integer kobo.
          </p>
          <p style={{ margin: '0 0 1.5rem', color: '#94a3b8', lineHeight: 1.65 }}>
            This application was built for an engineering assessment and operates strictly in sandbox mode. No real
            money moves through this deployment.
          </p>
          <div style={{ display: 'flex', gap: '0.75rem', flexWrap: 'wrap' }}>
            <a
              href="https://github.com/Sus-Nexus07/Paysplit"
              target="_blank"
              rel="noreferrer"
              className="ps-btn ps-btn-primary ps-btn-md"
            >
              View GitHub Repository →
            </a>
            <Link to="/" className="ps-btn ps-btn-outline ps-btn-md" style={{ color: '#ffffff', borderColor: 'rgba(255,255,255,0.28)' }}>
              ← Back to Home
            </Link>
          </div>
        </div>
      </main>
    </div>
  )
}
