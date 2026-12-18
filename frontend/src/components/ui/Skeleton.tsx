export function Skeleton({ width = '100%', height = '1rem' }: { width?: string; height?: string }) {
  return <div className="ps-skeleton" style={{ width, height }} aria-hidden="true" />
}

export function PageSkeleton() {
  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }} aria-label="Loading content" aria-busy="true">
      <div className="ps-grid-4">
        <div className="ps-card"><Skeleton height="4.5rem" /></div>
        <div className="ps-card"><Skeleton height="4.5rem" /></div>
        <div className="ps-card"><Skeleton height="4.5rem" /></div>
        <div className="ps-card"><Skeleton height="4.5rem" /></div>
      </div>
      <div className="ps-card">
        <Skeleton height="10rem" />
      </div>
    </div>
  )
}
