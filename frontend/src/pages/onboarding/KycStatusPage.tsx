import { useCallback, useEffect, useRef, useState, type ChangeEvent, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type { KYCStatus, StartKYCResponse } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { Button } from '../../components/ui/Button'
import { Input } from '../../components/ui/Input'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { useToast } from '../../components/ui/toast-context'
import { captureVideoFrameToJpegDataUrl, compressBlobToJpegDataUrl } from '../../lib/image'

function mapDisplayStatus(status: KYCStatus | null): string {
  switch (status) {
    case 'approved':
    case 'verified':
      return 'Approved'
    case 'pending':
      return 'In progress'
    case 'in_review':
      return 'Pending review'
    case 'rejected':
      return 'Action required'
    case 'failed':
      return 'Rejected'
    default:
      return 'Not started'
  }
}

export function KycStatusPage() {
  const { apiClient } = useAuth()
  const { showToast } = useToast()

  const [kycStatus, setKycStatus] = useState<KYCStatus | null>(null)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState<string | null>(null)

  const [idType, setIdType] = useState<'BVN' | 'NIN'>('BVN')
  const [idNumber, setIdNumber] = useState('')
  const [selfieDataUrl, setSelfieDataUrl] = useState<string | null>(null)
  const [provisionAfter, setProvisionAfter] = useState(true)

  const [cameraActive, setCameraActive] = useState(false)
  const [cameraError, setCameraError] = useState<string | null>(null)
  const videoRef = useRef<HTMLVideoElement | null>(null)
  const streamRef = useRef<MediaStream | null>(null)

  const [submitting, setSubmitting] = useState(false)
  const [actionError, setActionError] = useState<string | null>(null)
  const [actionRetryable, setActionRetryable] = useState(false)
  const [result, setResult] = useState<StartKYCResponse | null>(null)

  const stopCamera = useCallback(() => {
    if (streamRef.current) {
      for (const track of streamRef.current.getTracks()) {
        track.stop()
      }
      streamRef.current = null
    }
    setCameraActive(false)
  }, [])

  useEffect(() => {
    return () => stopCamera()
  }, [stopCamera])

  const load = useCallback(async () => {
    setLoading(true)
    setLoadError(null)
    try {
      const data = await apiClient.getMe()
      setKycStatus(data.latest_kyc?.Status ?? data.profile.kyc_status)
    } catch (err) {
      setLoadError(mapApiError(err).message)
    } finally {
      setLoading(false)
    }
  }, [apiClient])

  useEffect(() => {
    let active = true
    apiClient
      .getMe()
      .then((data) => {
        if (active) {
          setKycStatus(data.latest_kyc?.Status ?? data.profile.kyc_status)
          setLoadError(null)
        }
      })
      .catch((err) => {
        if (active) setLoadError(mapApiError(err).message)
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [apiClient])

  async function handleStartCamera() {
    setCameraError(null)
    if (!navigator.mediaDevices?.getUserMedia) {
      setCameraError('Camera access is not supported in this browser. Please upload a selfie photo below.')
      return
    }
    try {
      const stream = await navigator.mediaDevices.getUserMedia({
        video: { facingMode: 'user', width: { ideal: 640 }, height: { ideal: 480 } },
        audio: false,
      })
      streamRef.current = stream
      setCameraActive(true)
      if (videoRef.current) {
        videoRef.current.srcObject = stream
      }
    } catch {
      setCameraError('Camera permission was denied or unavailable. Please allow camera access or upload a selfie photo below.')
    }
  }

  function handleCaptureFrame() {
    if (!videoRef.current) return
    try {
      const jpeg = captureVideoFrameToJpegDataUrl(videoRef.current)
      setSelfieDataUrl(jpeg)
      stopCamera()
    } catch {
      setCameraError('Could not capture frame from camera. Try uploading a photo instead.')
    }
  }

  async function handleFileUpload(e: ChangeEvent<HTMLInputElement>) {
    setCameraError(null)
    const file = e.target.files?.[0]
    if (!file) return
    try {
      const jpeg = await compressBlobToJpegDataUrl(file)
      setSelfieDataUrl(jpeg)
      stopCamera()
    } catch (err) {
      setCameraError(err instanceof Error ? err.message : 'Unable to process image file.')
    }
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    setActionError(null)
    setActionRetryable(false)
    const trimmedId = idNumber.trim()
    if (!/^\d{11}$/.test(trimmedId)) {
      setActionError('Enter a valid 11-digit BVN or NIN.')
      return
    }
    if (!selfieDataUrl) {
      setActionError('Capture or upload a clear selfie before submitting.')
      return
    }

    setSubmitting(true)
    try {
      const res = await apiClient.startKyc({
        id_type: idType,
        id_number: trimmedId,
        selfie: selfieDataUrl,
        provision: provisionAfter,
      })
      // Never retain raw ID number or selfie in component state after submit.
      setIdNumber('')
      setSelfieDataUrl(null)
      setResult(res)
      setKycStatus(res.status)
      if (res.status === 'approved') {
        showToast('Identity approved!', 'success')
      } else if (res.status === 'pending' || res.status === 'in_review') {
        showToast('Verification is in progress.', 'info')
      } else {
        showToast('Verification requires your attention.', 'warning')
      }
    } catch (err) {
      setIdNumber('')
      const mapped = mapApiError(err)
      setActionError(mapped.message)
      setActionRetryable(mapped.isRetryable)
    } finally {
      setSubmitting(false)
    }
  }

  const isApproved = kycStatus === 'approved' || kycStatus === 'verified'
  const tone = isApproved
    ? 'success'
    : kycStatus === 'pending' || kycStatus === 'in_review'
      ? 'warning'
      : kycStatus === 'rejected' || kycStatus === 'failed'
        ? 'danger'
        : 'neutral'

  return (
    <AppShell
      title="Complete KYC"
      breadcrumbs={[
        { label: 'Dashboard', to: '/dashboard' },
        { label: 'Onboarding', to: '/onboarding/profile' },
        { label: 'Complete KYC' },
      ]}
    >
      {loading ? (
        <PageSkeleton />
      ) : loadError ? (
        <div className="ps-alert ps-alert-error" role="alert" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <span>{loadError}</span>
          <Button variant="outline" size="sm" onClick={() => void load()}>
            Retry
          </Button>
        </div>
      ) : (
        <div className="ps-grid-2" style={{ alignItems: 'start' }}>
          <aside className="ps-card-tint" aria-label="Verification steps">
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '1rem' }}>
              <h2 style={{ margin: 0, fontSize: '1.125rem', color: 'var(--color-blue-850)' }}>Identity Verification</h2>
              <StatusBadge label={mapDisplayStatus(kycStatus)} tone={tone} />
            </div>

            <ol style={{ margin: '0 0 1rem', paddingLeft: '1.25rem', display: 'grid', gap: '0.5rem', color: 'var(--color-blue-850)' }}>
              <li><strong>Profile Basics</strong> — Confirm your name matches your ID</li>
              <li><strong>Identity Verification</strong> — 11-digit BVN or NIN</li>
              <li><strong>Biometric Liveness</strong> — Clear live or uploaded selfie</li>
            </ol>

            <p style={{ margin: 0, fontSize: '0.875rem', color: 'var(--color-gray-700)' }}>
              Your BVN/NIN and selfie are transmitted over TLS to our approved verification partner only. PaySplit never stores your raw BVN, NIN, or selfie image.
            </p>
          </aside>

          <section className="ps-card" aria-label="KYC verification form">
            {result ? (
              <div
                aria-live="polite"
                className={`ps-alert ${
                  result.status === 'approved'
                    ? 'ps-alert-success'
                    : result.status === 'pending' || result.status === 'in_review'
                      ? 'ps-alert-warning'
                      : 'ps-alert-error'
                }`}
                style={{ marginBottom: '1rem' }}
              >
                <strong>{result.display_status}</strong> ({result.masked_id})
                {result.failure_reason ? <p style={{ margin: '0.375rem 0 0' }}>{result.failure_reason}</p> : null}
                {result.provision_error ? (
                  <p style={{ margin: '0.375rem 0 0' }}>
                    {result.provision_error}{' '}
                    <Link to="/onboarding/salary-account">Retry salary account provisioning →</Link>
                  </p>
                ) : null}
                {result.salary_account_provisioned && result.salary_account ? (
                  <p style={{ margin: '0.375rem 0 0' }}>
                    Salary account created: <strong>{result.salary_account.bank_name}</strong> ({result.salary_account.account_number})
                  </p>
                ) : null}
              </div>
            ) : null}

            {isApproved ? (
              <div style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
                <div className="ps-alert ps-alert-success">
                  Your identity is approved. You can now provision your dedicated salary account and activate split rules.
                </div>
                <div style={{ display: 'flex', gap: '0.75rem', flexWrap: 'wrap' }}>
                  <Link to="/onboarding/salary-account" className="ps-btn ps-btn-primary ps-btn-md">
                    Go to Salary Account
                  </Link>
                  <Link to="/rules" className="ps-btn ps-btn-outline ps-btn-md">
                    Manage Split Rules
                  </Link>
                </div>
              </div>
            ) : (
              <form onSubmit={handleSubmit} style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
                {actionError ? (
                  <div
                    className={`ps-alert ${actionRetryable ? 'ps-alert-warning' : 'ps-alert-error'}`}
                    role="alert"
                    style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '0.75rem', flexWrap: 'wrap' }}
                  >
                    <span>{actionError}</span>
                    {actionRetryable ? (
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() => {
                          setActionError(null)
                          setActionRetryable(false)
                        }}
                      >
                        Retry
                      </Button>
                    ) : null}
                  </div>
                ) : null}

                <div>
                  <span className="ps-label" style={{ display: 'block', marginBottom: '0.375rem' }}>
                    Select Identity Verification Method
                  </span>
                  <div style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }} role="radiogroup" aria-label="Identity type">
                    <Button
                      variant={idType === 'BVN' ? 'primary' : 'outline'}
                      size="sm"
                      onClick={() => setIdType('BVN')}
                    >
                      Bank Verification Number (BVN)
                    </Button>
                    <Button
                      variant={idType === 'NIN' ? 'primary' : 'outline'}
                      size="sm"
                      onClick={() => setIdType('NIN')}
                    >
                      National ID (NIN)
                    </Button>
                  </div>
                </div>

                <Input
                  label={idType === 'BVN' ? '11-digit BVN' : '11-digit NIN'}
                  inputMode="numeric"
                  maxLength={11}
                  placeholder="Enter 11 digits"
                  value={idNumber}
                  onChange={(e) => setIdNumber(e.target.value)}
                  hint="Never stored or displayed after submission."
                  required
                />

                <div className="ps-card" style={{ background: 'var(--color-surface-muted)', padding: '1rem' }}>
                  <div style={{ fontWeight: 600, marginBottom: '0.375rem', color: 'var(--color-blue-850)' }}>
                    Selfie Liveness Check
                  </div>
                  <p className="ps-field-hint" style={{ margin: '0 0 0.75rem' }}>
                    Ensure you are in good lighting and look directly into the camera frame.
                  </p>

                  {cameraError ? (
                    <div className="ps-alert ps-alert-warning" role="alert" style={{ marginBottom: '0.75rem' }}>
                      {cameraError}
                    </div>
                  ) : null}

                  {cameraActive ? (
                    <div style={{ display: 'flex', flexDirection: 'column', gap: '0.5rem', marginBottom: '0.75rem' }}>
                      <video
                        ref={videoRef}
                        autoPlay
                        playsInline
                        muted
                        style={{ width: '100%', maxHeight: '240px', borderRadius: 'var(--radius-md)', background: '#000' }}
                      />
                      <div style={{ display: 'flex', gap: '0.5rem' }}>
                        <Button size="sm" onClick={handleCaptureFrame}>
                          Capture Selfie
                        </Button>
                        <Button variant="outline" size="sm" onClick={stopCamera}>
                          Cancel Camera
                        </Button>
                      </div>
                    </div>
                  ) : null}

                  {selfieDataUrl ? (
                    <div style={{ display: 'flex', alignItems: 'center', gap: '0.75rem', marginBottom: '0.75rem' }}>
                      <img
                        src={selfieDataUrl}
                        alt="Captured selfie preview"
                        style={{ width: '80px', height: '80px', objectFit: 'cover', borderRadius: '9999px', border: '2px solid var(--color-green-500)' }}
                      />
                      <Button variant="outline" size="sm" onClick={() => setSelfieDataUrl(null)}>
                        Retake / Clear
                      </Button>
                    </div>
                  ) : null}

                  <div style={{ display: 'flex', gap: '0.75rem', flexWrap: 'wrap', alignItems: 'center' }}>
                    {!cameraActive ? (
                      <Button variant="outline" size="sm" onClick={() => void handleStartCamera()}>
                        Use Camera
                      </Button>
                    ) : null}
                    <label className="ps-btn ps-btn-outline ps-btn-sm" style={{ cursor: 'pointer' }}>
                      Upload Selfie Photo
                      <input
                        type="file"
                        accept="image/jpeg,image/png"
                        onChange={(e) => void handleFileUpload(e)}
                        className="sr-only"
                      />
                    </label>
                  </div>
                </div>

                <label style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', fontSize: '0.875rem' }}>
                  <input
                    type="checkbox"
                    checked={provisionAfter}
                    onChange={(e) => setProvisionAfter(e.target.checked)}
                  />
                  <span>Also create my dedicated salary account immediately after approval</span>
                </label>

                <Button type="submit" size="lg" loading={submitting}>
                  Verify Identity
                </Button>
              </form>
            )}
          </section>
        </div>
      )}
    </AppShell>
  )
}
