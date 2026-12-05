import type { Runner } from '../../api/runner'
import { runnerNote, runnerOptionLabel } from '../../utils/runner'
import styles from './runner-select.module.css'

interface RunnerSelectProps {
  id: string
  runners: Runner[]
  // the chosen runner, or '' for any runner
  value: string
  onChange: (value: string) => void
  isLoading?: boolean
}

export default function RunnerSelect({ id, runners, value, onChange, isLoading = false }: RunnerSelectProps) {
  const sorted = [...runners].sort((a, b) => a.name.localeCompare(b.name))
  // e.g. the runner of the task being re-run was deleted since
  const isMissing = value !== '' && !runners.some((runner) => runner.name === value)
  const note = isLoading ? 'Loading runners...' : runnerNote(runners, value)

  return (
    <div className={styles.wrap}>
      <select id={id} className={styles.select} value={value} onChange={(event) => onChange(event.target.value)}>
        <option value="">Any runner</option>
        {sorted.map((runner) => (
          <option key={runner.name} value={runner.name}>{runnerOptionLabel(runner)}</option>
        ))}
        {isMissing && <option value={value}>{isLoading ? value : `${value} · not registered`}</option>}
      </select>
      {note && <p className={styles.note}>{note}</p>}
    </div>
  )
}
