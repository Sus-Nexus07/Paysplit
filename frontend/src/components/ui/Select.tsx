import { useId, type SelectHTMLAttributes } from 'react'

export interface SelectOption {
  value: string
  label: string
}

export interface SelectProps extends SelectHTMLAttributes<HTMLSelectElement> {
  label: string
  options: SelectOption[]
  error?: string | null
  hint?: string
  placeholderOption?: string
}

export function Select({ label, options, error, hint, placeholderOption, id, className = '', ...rest }: SelectProps) {
  const generatedId = useId()
  const selectId = id ?? generatedId
  const errorId = `${selectId}-error`
  const hintId = `${selectId}-hint`
  const describedBy = [error ? errorId : null, hint ? hintId : null].filter(Boolean).join(' ') || undefined

  return (
    <div className="ps-field">
      <div style={{ display: 'flex', alignItems: 'center', gap: '0.25rem' }}>
        <label className="ps-label" htmlFor={selectId}>
          {label}
        </label>
        {rest.required ? (
          <span aria-hidden="true" style={{ color: 'var(--color-red-700)', fontWeight: 600 }}>
            *
          </span>
        ) : null}
      </div>
      <select
        id={selectId}
        className={`ps-select ${className}`.trim()}
        aria-invalid={Boolean(error)}
        aria-describedby={describedBy}
        {...rest}
      >
        {placeholderOption ? <option value="">{placeholderOption}</option> : null}
        {options.map((opt) => (
          <option key={opt.value} value={opt.value}>
            {opt.label}
          </option>
        ))}
      </select>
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
