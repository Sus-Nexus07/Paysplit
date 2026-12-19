import { Component, type ReactNode } from 'react'
import { Button } from './Button'

export interface ErrorBoundaryProps {
  children: ReactNode
  scope?: 'app' | 'route'
  resetKey?: string
}

interface ErrorBoundaryState {
  hasError: boolean
}

export class ErrorBoundary extends Component<ErrorBoundaryProps, ErrorBoundaryState> {
  state: ErrorBoundaryState = { hasError: false }

  static getDerivedStateFromError(): ErrorBoundaryState {
    return { hasError: true }
  }

  componentDidCatch(): void {
    // Intentionally omit raw error/component stack details to avoid leaking sensitive state.
    if (import.meta.env.DEV) {
      console.error('PaySplit UI error boundary caught a rendering error.')
    }
  }

  componentDidUpdate(prevProps: ErrorBoundaryProps): void {
    if (this.state.hasError && prevProps.resetKey !== this.props.resetKey) {
      this.setState({ hasError: false })
    }
  }

  render(): ReactNode {
    if (!this.state.hasError) {
      return this.props.children
    }

    const isRoute = this.props.scope === 'route'

    return (
      <main
        role="alert"
        aria-live="assertive"
        style={{
          minHeight: isRoute ? '60vh' : '100vh',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          padding: '1.5rem',
        }}
      >
        <section className="ps-card" style={{ maxWidth: '460px', width: '100%', textAlign: 'center' }}>
          <h1 style={{ margin: '0 0 0.5rem', fontSize: '1.25rem', color: 'var(--color-blue-850)' }}>
            Something went wrong
          </h1>
          <p style={{ margin: '0 0 1.25rem', fontSize: '0.9375rem', color: 'var(--color-gray-700)' }}>
            We hit an unexpected display issue. Your account and balances are safe. Reload the page to continue.
          </p>
          <div style={{ display: 'flex', justifyContent: 'center', gap: '0.75rem', flexWrap: 'wrap' }}>
            <Button variant="primary" onClick={() => window.location.reload()}>
              Reload
            </Button>
            {isRoute ? (
              <a href="/dashboard" className="ps-btn ps-btn-outline ps-btn-md">
                Back to Dashboard
              </a>
            ) : null}
          </div>
        </section>
      </main>
    )
  }
}
