import { Link } from 'react-router-dom'
import { AppShell } from '../components/ui/AppShell'
import { EmptyState } from '../components/ui/EmptyState'

export function ComingSoonPage({ title }: { title: string }) {
  return (
    <AppShell title={title} breadcrumbs={[{ label: 'Dashboard', to: '/dashboard' }, { label: title }]}>
      <EmptyState
        title={`${title} is coming in the next phase`}
        description="This section is scheduled for Phase 2 of the PaySplit web app. Your balances, wallets, beneficiaries, and split rules are live."
        action={
          <Link to="/dashboard" className="ps-btn ps-btn-primary ps-btn-md">
            Back to Dashboard
          </Link>
        }
      />
    </AppShell>
  )
}
