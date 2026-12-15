import { reactive } from 'vue'

export const session = reactive<{ checked: boolean; user: string | null }>({
  checked: false,
  user: null,
})
