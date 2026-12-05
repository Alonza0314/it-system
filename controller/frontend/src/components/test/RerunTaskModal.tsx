import { useEffect, useMemo, useState } from 'react'
import {
  Configuration,
  DefaultApi,
  type NfPr,
  type TestDetail,
} from '../../api'
import { getRunners, type Runner } from '../../api/runner'
import { getUserHeader } from '../../utils/auth'
import { isPipelineStep } from '../../utils/task'
import Modal from '../modal/modal'
import RunnerSelect from './RunnerSelect'
import styles from './rerun-task-modal.module.css'
import { apiBasePath } from '../../utils/apiBase'

interface RerunTaskModalProps {
  // The task to run again; the modal is closed when it is null
  task: { id?: number; tests?: TestDetail[]; nfPrList?: NfPr[]; selectedRunner?: string } | null
  onClose: () => void
  onSuccess: (message: string) => void
  onError: (message: string) => void
}

export default function RerunTaskModal({ task, onClose, onSuccess, onError }: RerunTaskModalProps) {
  const [isSubmitting, setIsSubmitting] = useState(false)
  // null until the runner list is loaded
  const [runners, setRunners] = useState<Runner[] | null>(null)
  // The runner picked for the task the modal is open for. Until one is picked,
  // the new task goes to the runner the task chose.
  const [choice, setChoice] = useState<{ taskId?: number; runner: string } | null>(null)
  const isOpen = task !== null
  const runner = choice && choice.taskId === task?.id ? choice.runner : (task?.selectedRunner || '')

  const api = useMemo(() => new DefaultApi(new Configuration({
    basePath: apiBasePath,
    accessToken: () => localStorage.getItem('token') || '',
  })), [])

  useEffect(() => {
    if (!isOpen) {
      return
    }

    let active = true
    getRunners()
      .then((list) => {
        if (active) {
          setRunners(list)
        }
      })
      .catch(() => {
        if (active) {
          onError('Failed to load runners')
        }
      })

    return () => {
      active = false
    }
  }, [isOpen, onError])

  const testcases = (task?.tests || []).filter((test) => !isPipelineStep(test.name))

  function handleClose() {
    setChoice(null)
    onClose()
  }

  async function handleRerun() {
    if (!task?.id) {
      return
    }

    setIsSubmitting(true)
    try {
      const response = await api.rerunTask(task.id, runner || undefined, {
        headers: getUserHeader(),
      })
      onSuccess(response.data.message || `Task ${task.id} submitted again`)
      handleClose()
    } catch (error: unknown) {
      const message =
        typeof error === 'object' &&
        error !== null &&
        'response' in error &&
        typeof (error as { response?: { data?: { message?: string } } }).response?.data?.message === 'string'
          ? (error as { response?: { data?: { message?: string } } }).response?.data?.message || 'Failed to re-run task'
          : 'Failed to re-run task'
      onError(message)
    } finally {
      setIsSubmitting(false)
    }
  }

  return (
    <Modal
      isOpen={isOpen}
      onClose={handleClose}
      title={`Re-run Task #${task?.id ?? '-'}`}
      onSubmit={handleRerun}
      submitText={isSubmitting ? 'Submitting...' : 'Confirm Re-run'}
      submitDisabled={isSubmitting || !task?.id}
    >
      <div className={styles.body}>
        <p className={styles.title}>
          A new task with the same testcases and NF PRs will be submitted under your account.
          Each PR is fetched again, so its latest commit is tested.
        </p>

        <section className={styles.section}>
          <p className={styles.label}>Testcases</p>
          <div className={styles.chips}>
            {testcases.map((test) => (
              <span key={test.name} className={styles.chip}>{test.name}</span>
            ))}
          </div>
        </section>

        <section className={styles.section}>
          <p className={styles.label}>NF / PR</p>
          {task?.nfPrList && task.nfPrList.length > 0 ? (
            <ul className={styles.list}>
              {task.nfPrList.map((item) => (
                <li key={`${item.nfName}-${item.pr}`}>
                  {item.nfName.toUpperCase()} / PR #{item.pr}
                </li>
              ))}
            </ul>
          ) : (
            <p className={styles.empty}>No NF PR</p>
          )}
        </section>

        <section className={styles.section}>
          <p className={styles.label}>Runner</p>
          <RunnerSelect
            id="rerun-runner"
            runners={runners || []}
            value={runner}
            onChange={(value) => setChoice({ taskId: task?.id, runner: value })}
            isLoading={runners === null}
          />
        </section>
      </div>
    </Modal>
  )
}
