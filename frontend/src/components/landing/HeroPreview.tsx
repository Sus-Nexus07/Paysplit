export function HeroPreview() {
  return (
    <div className="ps-landing-laptop-wrap">
      <div className="ps-landing-laptop" aria-label="PaySplit dashboard preview using sample data">
        <div className="ps-landing-laptop-notch" aria-hidden="true" />
        <div className="ps-landing-screen">
          <div
            style={{
              background: 'linear-gradient(135deg, #070b10 0%, #0f324a 100%)',
              color: '#ffffff',
              padding: '0.875rem 1rem 1rem',
              display: 'grid',
              gap: '0.625rem',
            }}
          >
            <div
              style={{
                display: 'flex',
                justifyContent: 'space-between',
                alignItems: 'center',
                gap: '0.5rem',
                fontSize: '0.75rem',
              }}
            >
              <span style={{ fontWeight: 700, color: '#ffffff', letterSpacing: '-0.01em' }}>Paysplit</span>
              <span
                style={{
                  background: 'rgba(255, 255, 255, 0.1)',
                  color: '#cbd5e1',
                  padding: '0.125rem 0.5rem',
                  borderRadius: '9999px',
                  fontWeight: 500,
                  fontSize: '0.625rem',
                }}
              >
                Sample data
              </span>
            </div>

            <div
              style={{
                display: 'flex',
                justifyContent: 'space-between',
                alignItems: 'center',
                gap: '0.75rem',
                flexWrap: 'wrap',
              }}
            >
              <div>
                <div style={{ fontSize: '0.9375rem', fontWeight: 700 }}>Welcome back, Ada!</div>
                <div style={{ fontSize: '0.6875rem', color: '#c2e5fc', marginTop: '0.15rem' }}>
                  Salary received: ₦850,000 · Allocated: ₦612,500
                </div>
              </div>
              <span
                style={{
                  fontSize: '0.6875rem',
                  fontWeight: 600,
                  padding: '0.2rem 0.5rem',
                  borderRadius: '6px',
                  background: 'rgba(51, 167, 245, 0.2)',
                  color: '#e0f2fe',
                }}
              >
                4 active rules
              </span>
            </div>
          </div>

          <div style={{ padding: '0.875rem', display: 'grid', gap: '0.75rem' }}>
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(4, minmax(0, 1fr))', gap: '0.5rem' }}>
              <div style={{ background: '#ffffff', border: '1px solid var(--color-gray-150)', borderRadius: '8px', padding: '0.55rem' }}>
                <div style={{ fontSize: '0.625rem', color: 'var(--color-gray-600)' }}>Unallocated</div>
                <div style={{ fontSize: '0.875rem', fontWeight: 700, color: 'var(--color-blue-850)' }}>₦237,500</div>
              </div>
              <div style={{ background: '#ffffff', border: '1px solid var(--color-gray-150)', borderRadius: '8px', padding: '0.55rem' }}>
                <div style={{ fontSize: '0.625rem', color: 'var(--color-gray-600)' }}>Split Allocated</div>
                <div style={{ fontSize: '0.875rem', fontWeight: 700, color: 'var(--color-blue-850)' }}>₦612,500</div>
              </div>
              <div style={{ background: '#ffffff', border: '1px solid var(--color-gray-150)', borderRadius: '8px', padding: '0.55rem' }}>
                <div style={{ fontSize: '0.625rem', color: 'var(--color-gray-600)' }}>Goal Wallets</div>
                <div style={{ fontSize: '0.875rem', fontWeight: 700, color: 'var(--color-blue-850)' }}>₦477,500</div>
              </div>
              <div style={{ background: '#ffffff', border: '1px solid var(--color-gray-150)', borderRadius: '8px', padding: '0.55rem' }}>
                <div style={{ fontSize: '0.625rem', color: 'var(--color-gray-600)' }}>Bank Transfers</div>
                <div style={{ fontSize: '0.875rem', fontWeight: 700, color: 'var(--color-blue-850)' }}>₦135,000</div>
              </div>
            </div>

            <div
              style={{
                background: '#ffffff',
                border: '1px solid var(--color-gray-150)',
                borderRadius: '8px',
                padding: '0.75rem',
                display: 'grid',
                gap: '0.45rem',
                fontSize: '0.75rem',
              }}
            >
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '0.125rem' }}>
                <strong style={{ color: 'var(--color-blue-850)', fontSize: '0.75rem' }}>Partition Summary</strong>
                <span style={{ color: 'var(--color-gray-600)', fontSize: '0.6875rem' }}>Gross: ₦850,000</span>
              </div>

              <div
                style={{
                  display: 'flex',
                  justifyContent: 'space-between',
                  padding: '0.45rem 0.625rem',
                  background: 'var(--color-wallet-green-bg)',
                  borderRadius: '6px',
                }}
              >
                <span>Emergency Buffer (20% rule)</span>
                <strong>₦170,000</strong>
              </div>
              <div
                style={{
                  display: 'flex',
                  justifyContent: 'space-between',
                  padding: '0.45rem 0.625rem',
                  background: 'var(--color-wallet-orange-bg)',
                  borderRadius: '6px',
                }}
              >
                <span>Rent Reserve (Fixed rule)</span>
                <strong>₦307,500</strong>
              </div>
              <div
                style={{
                  display: 'flex',
                  justifyContent: 'space-between',
                  padding: '0.45rem 0.625rem',
                  background: 'var(--color-wallet-purple-bg)',
                  borderRadius: '6px',
                }}
              >
                <span>Family Support Transfer</span>
                <strong>₦135,000</strong>
              </div>
            </div>
          </div>
        </div>
      </div>
      <div className="ps-landing-laptop-base" aria-hidden="true" />
    </div>
  )
}
