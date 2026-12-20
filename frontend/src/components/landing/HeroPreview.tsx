export function HeroPreview() {
  return (
    <div className="ps-landing-laptop" aria-label="PaySplit dashboard preview using sample data">
      <div className="ps-landing-screen">
        <div
          style={{
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
            padding: '0.625rem 1rem',
            background: '#ffffff',
            borderBottom: '1px solid var(--color-gray-150)',
            fontSize: '0.75rem',
          }}
        >
          <strong style={{ color: 'var(--color-blue-850)' }}>Paysplit</strong>
          <span
            style={{
              background: 'var(--color-blue-50)',
              color: 'var(--color-blue-800)',
              padding: '0.125rem 0.5rem',
              borderRadius: '9999px',
              fontWeight: 600,
            }}
          >
            Sample data — Sandbox preview
          </span>
        </div>

        <div
          style={{
            background: 'linear-gradient(135deg, #071928 0%, #0f324a 100%)',
            color: '#ffffff',
            padding: '1rem',
          }}
        >
          <div style={{ fontSize: '0.9375rem', fontWeight: 700 }}>Welcome back, Ada!</div>
          <div style={{ fontSize: '0.75rem', color: '#c2e5fc', marginTop: '0.2rem' }}>
            Current cycle · Main available: ₦237,500
          </div>
        </div>

        <div style={{ padding: '1rem', display: 'grid', gap: '0.75rem' }}>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, minmax(0, 1fr))', gap: '0.5rem' }}>
            <div style={{ background: '#ffffff', border: '1px solid var(--color-gray-150)', borderRadius: '8px', padding: '0.625rem' }}>
              <div style={{ fontSize: '0.6875rem', color: 'var(--color-gray-600)' }}>Salary Received</div>
              <div style={{ fontSize: '0.9375rem', fontWeight: 700, color: 'var(--color-blue-850)' }}>₦850,000</div>
            </div>
            <div style={{ background: '#ffffff', border: '1px solid var(--color-gray-150)', borderRadius: '8px', padding: '0.625rem' }}>
              <div style={{ fontSize: '0.6875rem', color: 'var(--color-gray-600)' }}>Allocated</div>
              <div style={{ fontSize: '0.9375rem', fontWeight: 700, color: 'var(--color-blue-850)' }}>₦612,500</div>
            </div>
            <div style={{ background: '#ffffff', border: '1px solid var(--color-gray-150)', borderRadius: '8px', padding: '0.625rem' }}>
              <div style={{ fontSize: '0.6875rem', color: 'var(--color-gray-600)' }}>Goal Wallets</div>
              <div style={{ fontSize: '0.9375rem', fontWeight: 700, color: 'var(--color-blue-850)' }}>₦477,500</div>
            </div>
          </div>

          <div style={{ display: 'grid', gap: '0.4rem', fontSize: '0.75rem' }}>
            <div
              style={{
                display: 'flex',
                justifyContent: 'space-between',
                padding: '0.5rem 0.625rem',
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
                padding: '0.5rem 0.625rem',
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
                padding: '0.5rem 0.625rem',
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
  )
}
