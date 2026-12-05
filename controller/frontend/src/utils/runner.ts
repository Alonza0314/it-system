import type { Runner } from '../api/runner'

function normalizeStatus(status: string) {
  const normalized = status.toLowerCase()
  return normalized === 'idel' ? 'idle' : normalized
}

// The label of a runner in a runner picker, e.g. "itn-r2 · running #812"
export function runnerOptionLabel(runner: Runner) {
  const status = normalizeStatus(runner.status)
  if (status === 'running' && runner.onGoingTask) {
    return `${runner.name} · running #${runner.onGoingTask}`
  }

  return `${runner.name} · ${status}`
}

// runnerNote says why a task for runner name would wait, or '' when the
// runner is idle and takes the task the next time it asks for one.
export function runnerNote(runners: Runner[], name: string) {
  if (!name) {
    return ''
  }

  const runner = runners.find((item) => item.name === name)
  if (!runner) {
    return `${name} is not registered. Choose another runner.`
  }

  const status = normalizeStatus(runner.status)
  if (status === 'offline') {
    return `${name} is offline. The task waits until it is back.`
  }
  if (status === 'running') {
    return `${name} is running task #${runner.onGoingTask}. The task waits until that one is done.`
  }

  return ''
}
