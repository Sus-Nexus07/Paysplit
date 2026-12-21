import { Link } from 'react-router-dom'
import { PublicHeader } from '../components/landing/PublicHeader'

export default function LandingPage() {
  return (
    <div className="ps-landing-single">
      <a href="#landing-main" className="ps-skip-link">
        Skip to main content
      </a>

      <PublicHeader />

      <main id="landing-main" className="ps-landing-hero-single">
        <div className="ps-landing-hero-copy">
          <h1 className="ps-landing-h1">
            We automate{' '}
            <br />
            salary partitions{' '}
            <br />
            that ignite{' '}
            <br />
            financial clarity.
          </h1>

          <div className="ps-store-badges" aria-label="Mobile apps coming soon">
            <div className="ps-store-pill" aria-label="App Store coming soon">
              <svg aria-hidden="true" width="18" height="20" viewBox="0 0 18 20" fill="currentColor">
                <path d="M14.9 10.6c0-2.1 1.7-3.1 1.8-3.2-1-1.4-2.5-1.6-3-1.7-1.3-.1-2.5.8-3.1.8-.7 0-1.7-.8-2.8-.7-1.4 0-2.7.8-3.5 2.1-1.5 2.6-.4 6.5 1.1 8.6.7 1 1.6 2.2 2.7 2.1 1.1 0 1.5-.7 2.8-.7 1.3 0 1.7.7 2.8.7 1.2 0 1.9-1 2.6-2.1.8-1.2 1.2-2.4 1.2-2.4-.1 0-2.6-1-2.6-3.5zM12.8 4.2c.6-.7 1-1.7.9-2.7-.9 0-2 .6-2.6 1.3-.5.6-1 1.6-.9 2.6 1 .1 2-.5 2.6-1.2z" />
              </svg>
              <span>
                <span className="ps-store-sub">Download on the</span>
                <strong className="ps-store-title">App Store</strong>
              </span>
            </div>

            <div className="ps-store-pill" aria-label="Google Play coming soon">
              <svg aria-hidden="true" width="18" height="20" viewBox="0 0 18 20" fill="none">
                <path d="M1.5 1.6C1.2 1.9 1 2.4 1 3v14c0 .6.2 1.1.5 1.4l.1.1 7.8-7.8v-.2L1.6 1.5l-.1.1z" fill="#33A7F5" />
                <path d="M12 13.1l-2.6-2.6v-.2L12 7.7l.1.1 3.1 1.7c.9.5.9 1.3 0 1.8l-3.1 1.7-.1.1z" fill="#FBBF24" />
                <path d="M12.1 13L9.4 10.4 1.5 18.3c.3.3.8.3 1.4 0l9.2-5.3z" fill="#F87171" />
                <path d="M12.1 7L2.9 1.7c-.6-.3-1.1-.3-1.4 0l7.9 7.9L12.1 7z" fill="#34D399" />
              </svg>
              <span>
                <span className="ps-store-sub">Download on the</span>
                <strong className="ps-store-title">Google play</strong>
              </span>
            </div>
          </div>

          <p className="ps-landing-sandbox-note">
            Sandbox environment · No real-money transfers ·{' '}
            <Link to="/about" style={{ color: '#85caf9' }}>
              Learn more
            </Link>
          </p>
        </div>

        <div className="ps-landing-mockup-wrap">
          <picture>
            <source type="image/webp" srcSet="/images/hero-laptop-1x.webp 1x, /images/hero-laptop-2x.webp 2x" />
            <img
              src="/images/hero-laptop-1x.png"
              srcSet="/images/hero-laptop-1x.png 1x, /images/hero-laptop-2x.png 2x"
              width={960}
              height={584}
              loading="eager"
              decoding="async"
              alt="Illustration of the PaySplit dashboard, sample data"
              className="ps-landing-mockup-img"
            />
          </picture>
        </div>
      </main>
    </div>
  )
}
