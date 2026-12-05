import { useNavigate } from 'react-router-dom'
import { formatTaskRunner } from '../../utils/task'
import styles from './task-card.module.css'

interface TaskCardProps {
  id: number
  username: string
  createTime: number
  status: 'pending' | 'ongoing' | 'history'
  // the runner that took the task; tasks finished before it was recorded have none
  runner?: string
  // the only runner that may take the task, when the user chose one
  selectedRunner?: string
}

function formatCreateTime(unixTime: number) {
  if (!unixTime) {
    return '-'
  }

  return new Date(unixTime * 1000).toLocaleString()
}

export default function TaskCard({ id, username, createTime, status, runner, selectedRunner }: TaskCardProps) {
  const navigate = useNavigate()
  const runnerText = formatTaskRunner(runner, selectedRunner)

  return (
    <button
      type="button"
      className={styles.card}
      onClick={() => navigate(`/test/task/${id}?from=${status}`)}
    >
      <div className={styles.header}>
        <p className={styles.id}>Task #{id}</p>
        <div className={styles.statusWrap}>
          {status === 'history' ? (
            <>
              <span className={styles.statusText}>Finished</span>
            </>
          ) : (
            <>
              <span
                className={`${styles.spinner} ${status === 'pending' ? styles.pendingSpinner : styles.ongoingSpinner}`}
                aria-hidden="true"
              />
              <span className={styles.statusText}>{status === 'pending' ? 'Pending' : 'Ongoing'}</span>
            </>
          )}
        </div>
      </div>

      <div className={styles.body}>
        <p><strong>User:</strong> {username || '-'}</p>
        <p><strong>Create Time:</strong> {formatCreateTime(createTime)}</p>
        {(runnerText || status !== 'pending') && <p><strong>Runner:</strong> {runnerText || '-'}</p>}
      </div>
    </button>
  )
}
