import { useEffect, useMemo, useRef, useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import {
  Configuration,
  DefaultApi,
  type GetGithubPRNfEnum,
  type GetGithubPRsNfEnum,
  type RequestSubmitTask,
  type ResponseGetTasks,
  type TaskSimple,
} from '../../api'
import { getUserHeader } from '../../utils/auth'
import NotificationContainer from '../../components/notifications/NotificationContainer'
import Modal from '../../components/modal/modal'
import { useNotifications } from '../../hooks/useNotifications'
import NfPrRow, { type PrLookup, type PrOption } from '../../components/test/NfPrRow'
import RunnerSelect from '../../components/test/RunnerSelect'
import TaskCard from '../../components/test/TaskCard'
import { getRunners, type Runner } from '../../api/runner'
import { runnerNote } from '../../utils/runner'
import { useTestcaseContext } from '../../context/testcase-context'
import styles from './test-page.module.css'
import { apiBasePath } from '../../utils/apiBase'

interface NfDef {
  label: string
  apiName: string
}

const NF_ORDER: NfDef[] = [
  { label: 'free5GC', apiName: 'free5gc' },
  { label: 'AMF', apiName: 'amf' },
  { label: 'AUSF', apiName: 'ausf' },
  { label: 'BSF', apiName: 'bsf' },
  { label: 'CHF', apiName: 'chf' },
  { label: 'N3IWF', apiName: 'n3iwf' },
  { label: 'NEF', apiName: 'nef' },
  { label: 'NRF', apiName: 'nrf' },
  { label: 'NSSF', apiName: 'nssf' },
  { label: 'PCF', apiName: 'pcf' },
  { label: 'SCP', apiName: 'scp' },
  { label: 'SMF', apiName: 'smf' },
  { label: 'TNGF', apiName: 'tngf' },
  { label: 'UDM', apiName: 'udm' },
  { label: 'UDR', apiName: 'udr' },
  { label: 'UPF', apiName: 'upf' },
  { label: 'WebConsole', apiName: 'webconsole' },
]

interface NfPrRowState {
  key: number
  nf: string
  pr: string
}

export default function TestPage() {
  const { errors, successes, addError, addSuccess, removeNotification } = useNotifications()
  const { testcases, hasLoaded: hasTestcasesLoaded, refreshTestcases } = useTestcaseContext()
  const location = useLocation()
  const navigate = useNavigate()
  const hasShownLocationMessage = useRef(false)

  const [isLoadingTasks, setIsLoadingTasks] = useState(false)
  const [isFormOpen, setIsFormOpen] = useState(false)
  const [isSubmittingTask, setIsSubmittingTask] = useState(false)
  const [isSubmitModalOpen, setIsSubmitModalOpen] = useState(false)
  const [isClearHistoryModalOpen, setIsClearHistoryModalOpen] = useState(false)
  const [isClearingHistory, setIsClearingHistory] = useState(false)
  const [confirmPayload, setConfirmPayload] = useState<RequestSubmitTask | null>(null)
  const [prsByNf, setPrsByNf] = useState<Record<string, PrOption[]>>({})
  const [loadingByNf, setLoadingByNf] = useState<Record<string, boolean>>({})
  const [hasFetchedByNf, setHasFetchedByNf] = useState<Record<string, boolean>>({})
  const [prLookupsByNf, setPrLookupsByNf] = useState<Record<string, Record<string, PrLookup>>>({})
  const [nfPrRows, setNfPrRows] = useState<NfPrRowState[]>([{ key: 0, nf: '', pr: '' }])
  const nextNfPrRowKey = useRef(1)
  const [selectedTestcases, setSelectedTestcases] = useState<string[]>([])
  const [runners, setRunners] = useState<Runner[]>([])
  const [isLoadingRunners, setIsLoadingRunners] = useState(false)
  // '' lets any runner take the task
  const [selectedRunner, setSelectedRunner] = useState('')
  const [pendingTasks, setPendingTasks] = useState<TaskSimple[]>([])
  const [ongoingTasks, setOngoingTasks] = useState<TaskSimple[]>([])
  const [historyTasks, setHistoryTasks] = useState<TaskSimple[]>([])

  const api = useMemo(() => new DefaultApi(new Configuration({
    basePath: apiBasePath,
    accessToken: () => localStorage.getItem('token') || '',
  })), [])

  const allSelected = testcases.length > 0 && selectedTestcases.length === testcases.length

  const groupedTestcases = useMemo(() => {
    const groups = new Map<string, typeof testcases>()

    for (const item of testcases) {
      const key = item.label || 'Unlabeled'
      const list = groups.get(key)
      if (list) {
        list.push(item)
      } else {
        groups.set(key, [item])
      }
    }

    return Array.from(groups.entries())
      .map(([label, items]) => [label, [...items].sort((a, b) => (a.id ?? 0) - (b.id ?? 0))] as const)
      .sort((a, b) => a[0].localeCompare(b[0]))
  }, [testcases])

  function extractErrorMessage(error: unknown, fallback: string) {
    return (
      typeof error === 'object'
      && error !== null
      && 'response' in error
      && typeof (error as { response?: { data?: { message?: string } } }).response?.data?.message === 'string'
    )
      ? (error as { response?: { data?: { message?: string } } }).response?.data?.message || fallback
      : fallback
  }

  function resetFormState() {
    setPrsByNf({})
    setLoadingByNf({})
    setHasFetchedByNf({})
    setPrLookupsByNf({})
    setNfPrRows([createNfPrRow()])
    setSelectedTestcases([])
    setSelectedRunner('')
  }

  function createNfPrRow(): NfPrRowState {
    return { key: nextNfPrRowKey.current++, nf: '', pr: '' }
  }

  async function refreshTaskQueues(options?: { showLoading?: boolean; notifyError?: boolean }) {
    const showLoading = options?.showLoading ?? true
    const notifyError = options?.notifyError ?? true

    if (showLoading) {
      setIsLoadingTasks(true)
    }

    try {
      const response = await api.getTasks({
        headers: getUserHeader(),
      })
      const taskData: ResponseGetTasks = response.data

      setPendingTasks(taskData.pendingTask || [])
      setOngoingTasks(taskData.ongoingTask || [])
      setHistoryTasks([...(taskData.historyTask || [])].sort((a, b) => Number(b.id || 0) - Number(a.id || 0)))
    } catch (error: unknown) {
      if (notifyError) {
        addError(extractErrorMessage(error, 'Failed to load tasks'))
      }
      setHistoryTasks([])
    } finally {
      if (showLoading) {
        setIsLoadingTasks(false)
      }
    }
  }

  useEffect(() => {
    refreshTaskQueues({ showLoading: true, notifyError: true }).catch(() => {
      addError('Failed to load tasks')
    })

    const timer = window.setInterval(() => {
      refreshTaskQueues({ showLoading: false, notifyError: false }).catch(() => {
        // Auto refresh errors are intentionally silent to avoid notification spam.
      })
    }, 5000)

    return () => {
      window.clearInterval(timer)
    }
  }, [addError])

  // Another page that sends the user here, e.g. after a re-run, passes its success
  // message in the location state. Show it once and drop it, so a reload does not repeat it.
  useEffect(() => {
    if (hasShownLocationMessage.current) {
      return
    }
    hasShownLocationMessage.current = true

    const success = (location.state as { success?: unknown } | null)?.success
    if (typeof success === 'string' && success !== '') {
      addSuccess(success)
      navigate(location.pathname, { replace: true, state: null })
    }
  }, [location, navigate, addSuccess])

  useEffect(() => {
    if (!isFormOpen || hasTestcasesLoaded) {
      return
    }

    refreshTestcases().catch((error: unknown) => {
      const message =
        error instanceof Error
          ? error.message
          : 'Failed to load testcases'
      addError(message)
    })
  }, [isFormOpen, hasTestcasesLoaded, refreshTestcases, addError])

  async function handleToggleNewTest() {
    const nextOpen = !isFormOpen
    setIsFormOpen(nextOpen)

    if (!nextOpen) {
      resetFormState()
      return
    }

    await loadRunners()
  }

  async function loadRunners() {
    setIsLoadingRunners(true)
    try {
      setRunners(await getRunners())
    } catch (error: unknown) {
      addError(extractErrorMessage(error, 'Failed to load runners'))
    } finally {
      setIsLoadingRunners(false)
    }
  }

  async function loadPrsForNf(apiName: string) {
    if (!isFormOpen || hasFetchedByNf[apiName] || loadingByNf[apiName]) {
      return
    }

    setLoadingByNf((prev) => ({ ...prev, [apiName]: true }))
    try {
      const response = await api.getGithubPRs(apiName as GetGithubPRsNfEnum, {
        headers: getUserHeader(),
      })

      setPrsByNf((prev) => ({
        ...prev,
        [apiName]: (response.data.prs || []).map((item) => ({
          number: item.number,
          title: item.title,
        })),
      }))
      setHasFetchedByNf((prev) => ({ ...prev, [apiName]: true }))
      addSuccess(`${apiName.toUpperCase()} PR list loaded`)
    } catch (error: unknown) {
      const message =
        typeof error === 'object' &&
        error !== null &&
        'response' in error &&
        typeof (error as { response?: { data?: { message?: string } } }).response?.data?.message === 'string'
          ? (error as { response?: { data?: { message?: string } } }).response?.data?.message || 'Failed to load PR list'
          : 'Failed to load PR list'
      addError(message)
    } finally {
      setLoadingByNf((prev) => ({ ...prev, [apiName]: false }))
    }
  }

  async function lookupPr(apiName: string, number: string) {
    if (prLookupsByNf[apiName]?.[number]) {
      return
    }

    const setLookup = (lookup: PrLookup) => setPrLookupsByNf((prev) => ({
      ...prev,
      [apiName]: { ...prev[apiName], [number]: lookup },
    }))

    setLookup({ status: 'loading' })
    try {
      const response = await api.getGithubPR(apiName as GetGithubPRNfEnum, Number(number), {
        headers: getUserHeader(),
      })
      const pr = response.data.pr
      setLookup(pr ? { status: 'found', title: pr.title, state: pr.state || 'open' } : { status: 'notFound' })
    } catch (error: unknown) {
      const status = (error as { response?: { status?: number } }).response?.status
      setLookup(status === 404 ? { status: 'notFound' } : { status: 'error' })
    }
  }

  async function handleSubmitTask() {
    const payload = prepareSubmitPayload()
    if (!payload) {
      return
    }

    setIsSubmitModalOpen(false)
    if (selectedTestcases.length === 0) {
      addError('Please select at least one testcase')
      return
    }

    setIsSubmittingTask(true)
    try {
      const response = await api.submitTask(payload, {
        headers: getUserHeader(),
      })
      addSuccess(response.data.message || 'Task submitted successfully')
      setIsFormOpen(false)
      setConfirmPayload(null)
      resetFormState()
      await refreshTaskQueues()
    } catch (error: unknown) {
      addError(extractErrorMessage(error, 'Failed to submit task'))
    } finally {
      setIsSubmittingTask(false)
    }
  }

  function prepareSubmitPayload() {
    if (selectedTestcases.length === 0) {
      addError('Please select at least one testcase')
      return null
    }

    const selectedRows = nfPrRows.filter((row) => row.nf)

    if (selectedRows.length === 0) {
      addError('Please select at least one NF')
      return null
    }

    const duplicateNf = selectedRows
      .map((row) => row.nf)
      .filter((nf, index, list) => list.indexOf(nf) !== index)
    if (duplicateNf.length > 0) {
      addError(`NF selected more than once: ${Array.from(new Set(duplicateNf)).join(', ')}`)
      return null
    }

    const missingPrNf = selectedRows.filter((row) => !row.pr).map((row) => row.nf)
    if (missingPrNf.length > 0) {
      addError(`Please select PR for: ${missingPrNf.join(', ')}`)
      return null
    }

    const missingScriptTestcases = selectedTestcases.filter((name) => {
      const testcase = testcases.find((item) => item.name === name)
      return !testcase?.script
    })
    if (missingScriptTestcases.length > 0) {
      addError(`Testcase missing script, please update it first: ${missingScriptTestcases.join(', ')}`)
      return null
    }

    const payload: RequestSubmitTask = {
      tests: selectedTestcases.map((name) => {
        const testcase = testcases.find((item) => item.name === name)
        return { name, script: testcase?.script || '' }
      }),
      nfPrList: selectedRows.map((row) => ({
        nfName: row.nf,
        pr: Number(row.pr),
      })),
      runner: selectedRunner || undefined,
    }

    return payload
  }

  function openSubmitModal() {
    const payload = prepareSubmitPayload()
    if (!payload) {
      return
    }

    setConfirmPayload(payload)
    setIsSubmitModalOpen(true)
  }

  function closeSubmitModal() {
    setIsSubmitModalOpen(false)
  }

  function openClearHistoryModal() {
    setIsClearHistoryModalOpen(true)
  }

  function closeClearHistoryModal() {
    setIsClearHistoryModalOpen(false)
  }

  async function handleClearHistory() {
    setIsClearingHistory(true)
    try {
      const response = await api.deleteTasksHistory({
        headers: getUserHeader(),
      })
      addSuccess(response.data.message || 'Tasks history deleted successfully')
      setIsClearHistoryModalOpen(false)
      await refreshTaskQueues()
    } catch (error: unknown) {
      addError(extractErrorMessage(error, 'Failed to clear task history'))
    } finally {
      setIsClearingHistory(false)
    }
  }

  // NFs that another row already uses are left out, so an NF cannot be picked twice
  function getNfOptions(rowKey: number) {
    return NF_ORDER
      .filter((nf) => !nfPrRows.some((row) => row.key !== rowKey && row.nf === nf.apiName))
      .map((nf) => ({ value: nf.apiName, label: nf.label }))
  }

  function updateRowNf(rowKey: number, apiName: string) {
    setNfPrRows((prev) => prev.map((row) => (row.key === rowKey ? { ...row, nf: apiName, pr: '' } : row)))

    loadPrsForNf(apiName).catch(() => {
      // Error notification is handled in loadPrsForNf
    })
  }

  function updateRowPr(rowKey: number, value: string) {
    setNfPrRows((prev) => prev.map((row) => (row.key === rowKey ? { ...row, pr: value } : row)))
  }

  function addNfPrRow() {
    setNfPrRows((prev) => [...prev, createNfPrRow()])
  }

  function removeNfPrRow(rowKey: number) {
    setNfPrRows((prev) => {
      const rest = prev.filter((row) => row.key !== rowKey)
      return rest.length > 0 ? rest : [createNfPrRow()]
    })
  }

  function toggleAllTestcases(checked: boolean) {
    if (checked) {
      setSelectedTestcases(testcases.map((item) => item.name))
      return
    }

    setSelectedTestcases([])
  }

  function toggleGroupTestcases(label: string, checked: boolean) {
    const namesInGroup = testcases
      .filter((item) => (item.label || 'Unlabeled') === label)
      .map((item) => item.name)

    setSelectedTestcases((prev) => {
      if (checked) {
        const merged = new Set(prev)
        namesInGroup.forEach((name) => merged.add(name))
        return Array.from(merged)
      }

      return prev.filter((name) => !namesInGroup.includes(name))
    })
  }

  function toggleSingleTestcase(name: string, checked: boolean) {
    setSelectedTestcases((prev) => {
      if (checked) {
        if (prev.includes(name)) {
          return prev
        }
        return [...prev, name]
      }

      return prev.filter((item) => item !== name)
    })
  }

  return (
    <section className={styles.page}>
      <NotificationContainer
        errors={errors}
        successes={successes}
        onClose={removeNotification}
      />

      <header className={styles.header}>
        <h2>Test</h2>
        <div className={styles.headerActions}>
          <button
            type="button"
            className={styles.refreshButton}
            onClick={() => refreshTaskQueues()}
            disabled={isLoadingTasks}
          >
            {isLoadingTasks ? 'Refreshing...' : 'Refresh'}
          </button>
          <button
            type="button"
            className={styles.newTestButton}
            onClick={handleToggleNewTest}
          >
            {isFormOpen ? 'Close New Test' : 'New Test'}
          </button>
          <button
            type="button"
            className={styles.clearHistoryButton}
            onClick={openClearHistoryModal}
            disabled={isClearingHistory || historyTasks.length === 0}
          >
            {isClearingHistory ? 'Clearing...' : 'Clear History'}
          </button>
        </div>
      </header>

      <section className={`${styles.formPanel} ${isFormOpen ? styles.formPanelOpen : ''}`} aria-hidden={!isFormOpen}>
        <div className={styles.formInner}>
          <div className={styles.formGrid}>
            <section className={styles.nfPrPicker}>
              <div className={styles.testcaseHeader}>
                <h3>NF PRs</h3>
                <p>Pick an NF, then search its PRs by number or title</p>
              </div>

              <div className={styles.nfPrRows}>
                {nfPrRows.map((row) => (
                  <NfPrRow
                    key={row.key}
                    nfOptions={getNfOptions(row.key)}
                    nf={row.nf}
                    prOptions={prsByNf[row.nf] || []}
                    pr={row.pr}
                    isLoadingPrs={Boolean(loadingByNf[row.nf])}
                    prLookups={prLookupsByNf[row.nf] || {}}
                    onLookupPr={(number) => lookupPr(row.nf, number)}
                    onSelectNf={(value) => updateRowNf(row.key, value)}
                    onSelectPr={(value) => updateRowPr(row.key, value)}
                    onRemove={() => removeNfPrRow(row.key)}
                  />
                ))}
              </div>

              <button
                type="button"
                className={styles.addNfPrButton}
                onClick={addNfPrRow}
                disabled={nfPrRows.length >= NF_ORDER.length}
              >
                + Add NF
              </button>
            </section>

            <section className={styles.testcasePicker}>
              <div className={styles.testcaseHeader}>
                <h3>Testcases</h3>
                <p>Multi-select with quick All option</p>
              </div>

              <label className={`${styles.testcaseOption} ${styles.allOption}`}>
                <input
                  type="checkbox"
                  checked={allSelected}
                  onChange={(event) => toggleAllTestcases(event.target.checked)}
                  disabled={testcases.length === 0}
                />
                <span>All</span>
              </label>

              <div className={styles.testcaseGroups}>
                {groupedTestcases.map(([label, items]) => {
                  const groupSelected = items.length > 0 && items.every((item) => selectedTestcases.includes(item.name))
                  return (
                    <div key={label} className={styles.testcaseGroup}>
                      <div className={styles.testcaseGroupHeader}>
                        <span className={styles.testcaseGroupLabel}>{label}</span>
                        <label className={`${styles.testcaseOption} ${styles.allOption}`}>
                          <input
                            type="checkbox"
                            checked={groupSelected}
                            onChange={(event) => toggleGroupTestcases(label, event.target.checked)}
                          />
                          <span>All</span>
                        </label>
                      </div>

                      <div className={styles.testcaseOptions}>
                        {items.map((item) => {
                          const checked = selectedTestcases.includes(item.name)
                          return (
                            <label key={item.name} className={styles.testcaseOption}>
                              <input
                                type="checkbox"
                                checked={checked}
                                onChange={(event) => toggleSingleTestcase(item.name, event.target.checked)}
                              />
                              <span>{item.name}</span>
                            </label>
                          )
                        })}
                      </div>
                    </div>
                  )
                })}

                {testcases.length === 0 && (
                  <p className={styles.noTestcases}>No testcase options available.</p>
                )}
              </div>
            </section>

            <section className={styles.runnerPicker}>
              <div className={styles.testcaseHeader}>
                <h3>Runner</h3>
                <p>Any runner takes the task, or only the runner you choose</p>
              </div>
              <div className={styles.runnerSelect}>
                <RunnerSelect
                  id="new-test-runner"
                  runners={runners}
                  value={selectedRunner}
                  onChange={setSelectedRunner}
                  isLoading={isLoadingRunners}
                />
              </div>
            </section>

            <div className={styles.submitRow}>
              <button
                type="button"
                className={styles.submitButton}
                onClick={openSubmitModal}
                disabled={isSubmittingTask}
              >
                {isSubmittingTask ? 'Submitting...' : 'Submit Task'}
              </button>
            </div>
          </div>
        </div>
      </section>

      <section className={styles.columns}>
        <article className={styles.columnCard}>
          <h3>Pending Queue</h3>
          <div className={styles.queueList}>
            {isLoadingTasks ? (
              <p className={styles.queueHint}>Loading pending tasks...</p>
            ) : pendingTasks.length === 0 ? (
              <p className={styles.queueHint}>No pending tasks</p>
            ) : (
              pendingTasks.map((task) => (
                <TaskCard
                  key={`pending-${task.id}`}
                  id={task.id}
                  username={task.username}
                  createTime={task.createTime}
                  status="pending"
                  runner={task.runner}
                  selectedRunner={task.selectedRunner}
                />
              ))
            )}
          </div>
        </article>
        <article className={styles.columnCard}>
          <h3>Ongoing Queue</h3>
          <div className={styles.queueList}>
            {isLoadingTasks ? (
              <p className={styles.queueHint}>Loading ongoing tasks...</p>
            ) : ongoingTasks.length === 0 ? (
              <p className={styles.queueHint}>No ongoing tasks</p>
            ) : (
              ongoingTasks.map((task) => (
                <TaskCard
                  key={`ongoing-${task.id}`}
                  id={task.id}
                  username={task.username}
                  createTime={task.createTime}
                  status="ongoing"
                  runner={task.runner}
                  selectedRunner={task.selectedRunner}
                />
              ))
            )}
          </div>
        </article>
        <article className={styles.columnCard}>
          <h3>History Record</h3>
          <div className={styles.queueList}>
            {isLoadingTasks ? (
              <p className={styles.queueHint}>Loading history tasks...</p>
            ) : historyTasks.length === 0 ? (
              <p className={styles.queueHint}>No history tasks</p>
            ) : (
              historyTasks.map((task) => (
                <TaskCard
                  key={`history-${task.id}`}
                  id={task.id}
                  username={task.username}
                  createTime={task.createTime}
                  status="history"
                  runner={task.runner}
                  selectedRunner={task.selectedRunner}
                />
              ))
            )}
          </div>
        </article>
      </section>

      <Modal
        isOpen={isSubmitModalOpen}
        onClose={closeSubmitModal}
        title="Confirm Submit Task"
        onSubmit={handleSubmitTask}
        submitText={isSubmittingTask ? 'Submitting...' : 'Confirm Submit'}
        submitDisabled={isSubmittingTask || !confirmPayload}
      >
        <div className={styles.confirmBody}>
          <p className={styles.confirmTitle}>Please confirm your selected options:</p>

          <section className={styles.confirmSection}>
            <p className={styles.confirmLabel}>Testcases</p>
            <div className={styles.confirmChips}>
              {(confirmPayload?.tests || []).map((test) => (
                <span key={test.name} className={styles.confirmChip}>
                  {test.name}
                  {test.script && ` (${test.script})`}
                </span>
              ))}
            </div>
          </section>

          <section className={styles.confirmSection}>
            <p className={styles.confirmLabel}>NF / PR</p>
            <ul className={styles.confirmList}>
              {(confirmPayload?.nfPrList || []).map((item) => (
                <li key={`${item.nfName}-${item.pr}`}>
                  {item.nfName.toUpperCase()} / PR #{item.pr}
                </li>
              ))}
            </ul>
          </section>

          <section className={styles.confirmSection}>
            <p className={styles.confirmLabel}>Runner</p>
            <p className={styles.confirmText}>{confirmPayload?.runner || 'Any runner'}</p>
            {confirmPayload?.runner && runnerNote(runners, confirmPayload.runner) && (
              <p className={styles.confirmNote}>{runnerNote(runners, confirmPayload.runner)}</p>
            )}
          </section>
        </div>
      </Modal>

      <Modal
        isOpen={isClearHistoryModalOpen}
        onClose={closeClearHistoryModal}
        title="Confirm Clear History"
        onSubmit={handleClearHistory}
        submitText={isClearingHistory ? 'Clearing...' : 'Confirm Clear'}
        submitDisabled={isClearingHistory}
      >
        <p className={styles.confirmTitle}>
          This will remove all history tasks. Continue?
        </p>
      </Modal>
    </section>
  )
}
