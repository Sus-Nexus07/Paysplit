import { Button } from './Button'
import { Modal } from './Modal'

export interface SignOutModalProps {
  open: boolean
  busy?: boolean
  onCancel: () => void
  onConfirm: () => void
}

export function SignOutModal({ open, busy, onCancel, onConfirm }: SignOutModalProps) {
  return (
    <Modal
      open={open}
      title="Sign out of Paysplit?"
      subtitle="If you sign out, you'll need to sign in again to access your account."
      onClose={onCancel}
    >
      <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '0.75rem', marginTop: '1.25rem' }}>
        <Button variant="outline" onClick={onCancel} disabled={busy}>
          Cancel
        </Button>
        <Button variant="primary" loading={busy} onClick={onConfirm}>
          Sign out
        </Button>
      </div>
    </Modal>
  )
}
