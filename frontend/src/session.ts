import { reactive } from 'vue'

export const session = reactive<{ checked: boolean; user: string | null; totp: boolean; version: string }>({
  checked: false,
  user: null,
  totp: false,
  version: '',
})
