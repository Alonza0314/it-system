// Pipeline steps the runner adds around the selected testcases
export const PIPELINE_STEPS = ['prepare_free5gc', 'fetch_prs', 'make_nf', 'cleanup']

export function isPipelineStep(name: string): boolean {
  return PIPELINE_STEPS.includes(name)
}

// The runner of a task as the pages show it: the runner that took the task,
// marked when the user chose it, or the chosen runner a pending task waits
// for. Empty for a pending task that any runner may take, and for a task that
// finished before runners were recorded.
export function formatTaskRunner(runner?: string, selectedRunner?: string): string {
  if (runner) {
    return selectedRunner ? `${runner} (selected)` : runner
  }

  return selectedRunner ? `Waiting for ${selectedRunner}` : ''
}
