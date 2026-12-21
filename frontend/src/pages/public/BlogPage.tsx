import { Link } from 'react-router-dom'
import { PublicHeader } from '../../components/landing/PublicHeader'

export function BlogPage() {
  return (
    <div className="ps-landing-single">
      <a href="#blog-main" className="ps-skip-link">
        Skip to main content
      </a>
      <PublicHeader />
      <main id="blog-main" className="ps-pub-page-main">
        <div className="ps-pub-card">
          <span className="ps-badge ps-badge-info" style={{ marginBottom: '0.75rem' }}>
            Blog
          </span>
          <h1 style={{ margin: '0 0 0.75rem', fontSize: '2rem', color: '#ffffff' }}>Coming soon</h1>
          <p style={{ margin: '0 0 1.5rem', color: '#cbd5e1', lineHeight: 1.65 }}>
            Engineering notes and product updates will be published here. No articles have been published yet.
          </p>
          <Link to="/" className="ps-btn ps-btn-outline ps-btn-md" style={{ color: '#ffffff', borderColor: 'rgba(255,255,255,0.28)' }}>
            ← Back to Home
          </Link>
        </div>
      </main>
    </div>
  )
}
