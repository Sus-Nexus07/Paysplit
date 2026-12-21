import { Link } from 'react-router-dom'
import { PublicHeader } from '../../components/landing/PublicHeader'

export function ContactPage() {
  return (
    <div className="ps-landing-single">
      <a href="#contact-main" className="ps-skip-link">
        Skip to main content
      </a>
      <PublicHeader />
      <main id="contact-main" className="ps-pub-page-main">
        <div className="ps-pub-card">
          <span className="ps-badge ps-badge-info" style={{ marginBottom: '0.75rem' }}>
            Contact
          </span>
          <h1 style={{ margin: '0 0 0.75rem', fontSize: '2rem', color: '#ffffff' }}>Project Repository</h1>
          <p style={{ margin: '0 0 1.5rem', color: '#cbd5e1', lineHeight: 1.65 }}>
            PaySplit is a sandbox engineering project. For source code, documentation, or issue tracking, visit the
            project repository on GitHub.
          </p>
          <div style={{ display: 'flex', gap: '0.75rem', flexWrap: 'wrap' }}>
            <a
              href="https://github.com/Sus-Nexus07/Paysplit"
              target="_blank"
              rel="noreferrer"
              className="ps-btn ps-btn-primary ps-btn-md"
            >
              Open GitHub Repository →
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
