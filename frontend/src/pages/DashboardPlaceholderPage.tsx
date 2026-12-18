import { useAuth } from '../auth/auth-context'

export function DashboardPlaceholderPage() {
  const { user, signOut } = useAuth()
  return (
    <main>
      <h1>PaySplit Dashboard (Placeholder)</h1>
      <p>Signed in as {user?.email}</p>
      <p>Visual screens will be built once the Figma PNGs are ready.</p>
      <button type="button" onClick={() => void signOut()}>
        Sign out
      </button>
    </main>
  )
}
