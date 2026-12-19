import type { BadgeTone } from '../components/ui/StatusBadge'

export interface StatusDisplay {
  label: string
  tone: BadgeTone
}

/**
 * Maps backend transaction, transfer, execution, and KYC statuses to accessible UI badges.
 * Explicitly ensures `awaiting_authorization` is shown as pending (never success or failed).
 */
export function mapStatusDisplay(rawStatus: string | undefined | null, subStatus?: string | null): StatusDisplay {
  const s = (rawStatus ?? '').trim().toLowerCase()
  const sub = (subStatus ?? '').trim().toLowerCase()

  if (sub === 'awaiting_authorization' || s === 'awaiting_authorization') {
    return { label: 'Pending authorization', tone: 'warning' }
  }

  switch (s) {
    case 'success':
    case 'completed':
    case 'approved':
    case 'verified':
    case 'active':
    case 'confirmed':
      return { label: capitalize(s), tone: 'success' }
    case 'pending':
    case 'processing':
    case 'in_review':
    case 'pending_review':
      return {
        label: s === 'in_review' || s === 'pending_review' ? 'Pending review' : capitalize(s),
        tone: 'warning',
      }
    case 'retrying':
    case 'partially_completed':
    case 'paused':
    case 'action_required':
      return { label: humanize(s), tone: 'warning' }
    case 'failed':
    case 'rejected':
    case 'reversed':
    case 'skipped':
      return { label: capitalize(s), tone: 'danger' }
    case 'draft':
    case 'unverified':
    case 'not_started':
    case 'inactive':
    default:
      return { label: s ? humanize(s) : 'Unknown', tone: 'neutral' }
  }
}

function capitalize(v: string): string {
  return v ? v.charAt(0).toUpperCase() + v.slice(1) : ''
}

function humanize(v: string): string {
  return v
    .split('_')
    .filter(Boolean)
    .map(capitalize)
    .join(' ')
}
