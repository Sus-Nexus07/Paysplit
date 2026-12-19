import { useCallback, useEffect, useState } from 'react'
import { mapApiError } from '../../api/errors'
import type { NotificationItem } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { Button } from '../../components/ui/Button'
import { EmptyState } from '../../components/ui/EmptyState'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { useToast } from '../../components/ui/toast-context'

export function NotificationsPage() {
  const { apiClient } = useAuth()
  const { showToast } = useToast()

  const [items, setItems] = useState<NotificationItem[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [markingId, setMarkingId] = useState<string | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const res = await apiClient.listNotifications(50, 0)
      setItems(res.notifications ?? [])
    } catch (err) {
      setError(mapApiError(err).message)
    } finally {
      setLoading(false)
    }
  }, [apiClient])

  useEffect(() => {
    let active = true
    apiClient
      .listNotifications(50, 0)
      .then((res) => {
        if (active) {
          setItems(res.notifications ?? [])
          setError(null)
        }
      })
      .catch((err) => {
        if (active) setError(mapApiError(err).message)
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [apiClient])

  async function markRead(id: string) {
    setMarkingId(id)
    try {
      await apiClient.markNotificationRead(id)
      setItems((prev) => prev.map((n) => (n.ID === id ? { ...n, IsRead: true } : n)))
      showToast('Notification marked as read.', 'success')
    } catch (err) {
      showToast(mapApiError(err).message, 'error')
    } finally {
      setMarkingId(null)
    }
  }

  return (
    <AppShell
      title="Notifications"
      breadcrumbs={[{ label: 'Dashboard', to: '/dashboard' }, { label: 'Notifications' }]}
    >
      {loading ? (
        <PageSkeleton />
      ) : error ? (
        <div className="ps-alert ps-alert-error" role="alert" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <span>{error}</span>
          <Button variant="outline" size="sm" onClick={() => void load()}>
            Retry
          </Button>
        </div>
      ) : items.length === 0 ? (
        <EmptyState
          title="No notifications yet"
          description="You'll be notified here about KYC updates, incoming salary, and split disbursements."
        />
      ) : (
        <div style={{ display: 'grid', gap: '0.75rem' }} aria-live="polite">
          {items.map((n) => (
            <article
              key={n.ID}
              className="ps-card"
              style={{
                display: 'flex',
                justifyContent: 'space-between',
                alignItems: 'flex-start',
                gap: '1rem',
                borderColor: n.IsRead ? undefined : 'var(--color-blue-200)',
                background: n.IsRead ? undefined : 'var(--color-blue-50)',
              }}
            >
              <div>
                <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', flexWrap: 'wrap' }}>
                  <strong style={{ color: 'var(--color-blue-850)' }}>{n.Title}</strong>
                  <StatusBadge label={n.IsRead ? 'Read' : 'Unread'} tone={n.IsRead ? 'neutral' : 'info'} />
                </div>
                <p style={{ margin: '0.35rem 0', fontSize: '0.9375rem', color: 'var(--color-gray-700)' }}>{n.Message}</p>
                <div className="ps-field-hint">{new Date(n.CreatedAt).toLocaleString()}</div>
              </div>
              {!n.IsRead ? (
                <Button variant="outline" size="sm" loading={markingId === n.ID} onClick={() => void markRead(n.ID)}>
                  Mark read
                </Button>
              ) : null}
            </article>
          ))}
        </div>
      )}
    </AppShell>
  )
}
