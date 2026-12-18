import type { ReactNode } from 'react'

export interface TableColumn<T> {
  key: string
  header: string
  render: (row: T) => ReactNode
}

export interface DataTableProps<T> {
  columns: TableColumn<T>[]
  rows: T[]
  getRowKey: (row: T) => string
  caption: string
}

export function DataTable<T>({ columns, rows, getRowKey, caption }: DataTableProps<T>) {
  return (
    <>
      <div className="ps-table-wrap">
        <table className="ps-table">
          <caption className="sr-only">{caption}</caption>
          <thead>
            <tr>
              {columns.map((col) => (
                <th key={col.key} scope="col">
                  {col.header}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr key={getRowKey(row)}>
                {columns.map((col) => (
                  <td key={col.key}>{col.render(row)}</td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="ps-table-mobile" aria-label={caption}>
        {rows.map((row) => (
          <div key={getRowKey(row)} className="ps-card" style={{ padding: '1rem' }}>
            <dl style={{ margin: 0, display: 'grid', gap: '0.5rem' }}>
              {columns.map((col) => (
                <div
                  key={col.key}
                  style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '0.75rem' }}
                >
                  <dt style={{ fontSize: '0.8125rem', fontWeight: 600, color: 'var(--color-gray-700)' }}>
                    {col.header}
                  </dt>
                  <dd style={{ margin: 0, textAlign: 'right' }}>{col.render(row)}</dd>
                </div>
              ))}
            </dl>
          </div>
        ))}
      </div>
    </>
  )
}
