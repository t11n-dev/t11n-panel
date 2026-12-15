// Global task runner: any page can start a backend task and the shared
// TaskModal follows its log live. Callbacks fire when the task ends.
import { reactive } from 'vue'
import { get, stream } from './api'

export interface TaskRef {
  id: string
  title: string
  status: 'running' | 'success' | 'failed'
  error?: string
}

interface State {
  open: boolean
  task: TaskRef | null
  lines: string[]
  recent: TaskRef[]
}

export const taskState = reactive<State>({ open: false, task: null, lines: [], recent: [] })

let close: (() => void) | null = null

/** Follow a task in the modal. Resolves with the final status. */
export function follow(task: TaskRef, opts: { show?: boolean } = {}): Promise<TaskRef> {
  close?.()
  taskState.task = { ...task }
  taskState.lines = []
  taskState.open = opts.show ?? true
  return new Promise((resolve) => {
    close = stream(
      `/tasks/${task.id}/events`,
      (l) => {
        taskState.lines.push(l)
        if (taskState.lines.length > 5000) taskState.lines.splice(0, 1000)
      },
      async (data) => {
        let t = data as TaskRef | null
        if (!t) t = await get<TaskRef>(`/tasks/${task.id}`).catch(() => ({ ...task, status: 'failed' as const }))
        if (taskState.task?.id === t.id) taskState.task = t
        refreshRecent()
        resolve(t)
      },
    )
    refreshRecent()
  })
}

export async function refreshRecent() {
  taskState.recent = await get<TaskRef[]>('/tasks').catch(() => taskState.recent)
}
