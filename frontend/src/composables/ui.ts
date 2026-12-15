import { ref } from 'vue'
import { useDialog, useMessage } from 'naive-ui'
import { ApiError } from '../api'
import { follow } from '../tasks'
import type { TaskRef } from '../tasks'
import { t } from '../i18n'

/** Shared helpers for pages: run an API call with toast feedback, confirm, follow tasks. */
export function useUi() {
  const message = useMessage()
  const dialog = useDialog()

  async function run<T>(fn: () => Promise<T>, ok?: string): Promise<T | undefined> {
    try {
      const r = await fn()
      if (ok) message.success(ok)
      return r
    } catch (e) {
      message.error(e instanceof ApiError ? e.message : String(e))
      return undefined
    }
  }

  function confirm(opts: { title: string; content?: string; danger?: boolean; ok?: string }): Promise<boolean> {
    return new Promise((resolve) => {
      const d = (opts.danger ? dialog.error : dialog.warning)({
        title: opts.title,
        content: opts.content,
        positiveText: opts.ok ?? (opts.danger ? t('common.delete') : t('common.confirm')),
        negativeText: t('common.cancel'),
        onPositiveClick: () => resolve(true),
        onNegativeClick: () => resolve(false),
        onClose: () => resolve(false),
        onMaskClick: () => resolve(false),
      })
      void d
    })
  }

  /** Start a task request and follow its log; resolves true on success. */
  async function task(start: () => Promise<TaskRef>, okMsg?: string): Promise<boolean> {
    const ref = await run(start)
    if (!ref) return false
    const res = await follow(ref)
    if (res.status === 'success') {
      if (okMsg) message.success(okMsg)
      return true
    }
    return false
  }

  return { message, dialog, run, confirm, task }
}

/** Loader with a loading flag. */
export function useLoader<T>(fn: () => Promise<T>, initial: T) {
  const data = ref(initial) as { value: T }
  const loading = ref(false)
  const error = ref('')
  async function load() {
    loading.value = true
    try {
      data.value = await fn()
      error.value = ''
    } catch (e) {
      error.value = e instanceof ApiError ? e.message : String(e)
    } finally {
      loading.value = false
    }
  }
  return { data, loading, error, load }
}
