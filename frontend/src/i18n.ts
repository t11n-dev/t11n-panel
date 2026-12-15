// Minimal i18n: English is the default, the choice is kept in localStorage.
import { ref } from 'vue'

const en = {
  'login.username': 'Username',
  'login.password': 'Password',
  'login.submit': 'Sign in',
  'nav.overview': 'Overview',
  'nav.runtimes': 'Runtimes',
  'nav.logout': 'Sign out',
  'dash.load': 'Load',
  'dash.download': '↓ Download',
  'dash.upload': '↑ Upload',
  'dash.system': 'System',
  'rt.notReady': '{name} is not available',
  'rt.pickVersion': 'Select a version',
  'rt.install': 'Install',
  'rt.version': 'Version',
  'rt.path': 'Path',
  'rt.remove': 'Remove',
  'rt.empty': 'No version installed',
  'rt.confirmTitle': 'Uninstall',
  'rt.confirmBody': 'Uninstall {name} {version}? Apps using this version will stop working.',
  'common.cancel': 'Cancel',
}

type Key = keyof typeof en

const vi: Record<Key, string> = {
  'login.username': 'Tài khoản',
  'login.password': 'Mật khẩu',
  'login.submit': 'Đăng nhập',
  'nav.overview': 'Tổng quan',
  'nav.runtimes': 'Runtimes',
  'nav.logout': 'Đăng xuất',
  'dash.load': 'Tải',
  'dash.download': '↓ Tải xuống',
  'dash.upload': '↑ Tải lên',
  'dash.system': 'Hệ thống',
  'rt.notReady': '{name} chưa sẵn sàng',
  'rt.pickVersion': 'Chọn phiên bản',
  'rt.install': 'Cài đặt',
  'rt.version': 'Phiên bản',
  'rt.path': 'Đường dẫn',
  'rt.remove': 'Gỡ',
  'rt.empty': 'Chưa cài phiên bản nào',
  'rt.confirmTitle': 'Gỡ cài đặt',
  'rt.confirmBody': 'Gỡ {name} {version}? Các app đang dùng phiên bản này sẽ ngừng chạy.',
  'common.cancel': 'Huỷ',
}

const messages = { en, vi }
export type Locale = keyof typeof messages
export const locales: { label: string; value: Locale }[] = [
  { label: 'English', value: 'en' },
  { label: 'Tiếng Việt', value: 'vi' },
]

const saved = localStorage.getItem('t11n.locale')
export const locale = ref<Locale>(saved === 'vi' ? 'vi' : 'en')

export function setLocale(l: Locale) {
  locale.value = l
  localStorage.setItem('t11n.locale', l)
  document.documentElement.lang = l
}
document.documentElement.lang = locale.value

export function t(key: Key, params: Record<string, string> = {}): string {
  return messages[locale.value][key].replace(/\{(\w+)\}/g, (_, k: string) => params[k] ?? '')
}
