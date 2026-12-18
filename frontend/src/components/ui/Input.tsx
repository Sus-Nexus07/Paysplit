import { useId, type InputHTMLAttributes } from 'react'

export interface InputProps extends InputHTMLAttributes<HTMLInputElement> {
  label: string
  error?: string | null
  hint?: string
}

export function Input({ label, error, hint, id, className = '', ...rest }: InputProps) {
  const generatedId = useId()
  const inputId = id ?? generatedId
  const errorId = `${inputId}-error`
  const hintId = `${inputId}-hint`
  const describedBy = [error ? errorId : null, hint ? hintId : null].filter(Boolean).join(' ') || undefined

  return (
    <div className="ps-field">
      <div style={{ display: 'flex', alignItems: 'center', gap: '0.25rem' }}>
        <label className="ps-label" htmlFor={inputId}>
          {label}
        </label>
        {rest.required ? (
          <span aria-hidden="true" style={{ color: 'var(--color-red-700)', fontWeight: 600 }}>
            *
          </span>
        ) : null}
      </div>
      <input
        id={inputId}
        className={`ps-input ${className}`.trim()}
        aria-invalid={Boolean(error)}
        aria-describedby={describedBy}
        {...rest}
      />
      {hint ? (
        <span id={hintId} className="ps-field-hint">
          {hint}
        </span>
      ) : null}
      {error ? (
        <span id={errorId} className="ps-field-error" role="alert">
          {error}
        </span>
      ) : null}
    </div>
  )
}
