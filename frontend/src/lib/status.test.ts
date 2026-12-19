import { describe, expect, it } from 'vitest'
import { mapStatusDisplay } from './status'

describe('mapStatusDisplay', () => {
  it('maps awaiting_authorization as pending warning and never success or failed', () => {
    const res = mapStatusDisplay('pending', 'awaiting_authorization')
    expect(res.label).toBe('Pending authorization')
    expect(res.tone).toBe('warning')

    const direct = mapStatusDisplay('awaiting_authorization')
    expect(direct.label).toBe('Pending authorization')
    expect(direct.tone).toBe('warning')
  })

  it('maps standard transaction and transfer statuses cleanly', () => {
    expect(mapStatusDisplay('success')).toEqual({ label: 'Success', tone: 'success' })
    expect(mapStatusDisplay('pending')).toEqual({ label: 'Pending', tone: 'warning' })
    expect(mapStatusDisplay('retrying')).toEqual({ label: 'Retrying', tone: 'warning' })
    expect(mapStatusDisplay('failed')).toEqual({ label: 'Failed', tone: 'danger' })
  })
})
