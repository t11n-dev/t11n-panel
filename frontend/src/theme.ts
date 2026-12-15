import { computed, ref, watchEffect } from 'vue'
import { darkTheme, useOsTheme } from 'naive-ui'
import type { GlobalThemeOverrides } from 'naive-ui'

export type ThemeMode = 'auto' | 'light' | 'dark'

const saved = localStorage.getItem('t11n.theme') as ThemeMode | null
export const themeMode = ref<ThemeMode>(saved ?? 'dark')

export function setThemeMode(m: ThemeMode) {
  themeMode.value = m
  localStorage.setItem('t11n.theme', m)
}

const os = useOsTheme()
export const isDark = computed(() => (themeMode.value === 'auto' ? os.value === 'dark' : themeMode.value === 'dark'))
export const naiveTheme = computed(() => (isDark.value ? darkTheme : null))

watchEffect(() => {
  document.documentElement.dataset.theme = isDark.value ? 'dark' : 'light'
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', isDark.value ? '#0b0d12' : '#f6f7fb')
})

const font = "'Inter Variable', Inter, system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif"
const mono = "'JetBrains Mono Variable', 'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, monospace"

const shared: GlobalThemeOverrides = {
  common: {
    fontFamily: font,
    fontFamilyMono: mono,
    primaryColor: '#6366F1',
    primaryColorHover: '#818CF8',
    primaryColorPressed: '#4F46E5',
    primaryColorSuppl: '#818CF8',
    infoColor: '#06B6D4',
    infoColorHover: '#22D3EE',
    infoColorPressed: '#0891B2',
    successColor: '#10B981',
    successColorHover: '#34D399',
    successColorPressed: '#059669',
    warningColor: '#F59E0B',
    errorColor: '#EF4444',
    errorColorHover: '#F87171',
    borderRadius: '8px',
    borderRadiusSmall: '6px',
    fontSize: '14px',
    fontSizeMedium: '14px',
    heightMedium: '36px',
  },
  Card: { borderRadius: '14px', paddingMedium: '20px 22px' },
  Button: { fontWeight: '500', paddingMedium: '0 16px', textColorPrimary: '#fff', textColorHoverPrimary: '#fff', textColorPressedPrimary: '#fff', textColorFocusPrimary: '#fff', textColorDisabledPrimary: '#fff' },
  DataTable: { thFontWeight: '600', borderRadius: '12px' },
  Tag: { borderRadius: '6px' },
  Drawer: { bodyPadding: '20px 24px' },
  Tabs: { tabColorSegment: '#6366f1', tabTextColorActiveSegment: '#fff', tabTextColorHoverSegment: '#818cf8' },
  Menu: { borderRadius: '8px', itemHeight: '38px' },
}

export const themeOverrides = computed<GlobalThemeOverrides>(() =>
  isDark.value
    ? {
        ...shared,
        common: {
          ...shared.common,
          bodyColor: '#0b0d12',
          cardColor: '#12151c',
          modalColor: '#141821',
          popoverColor: '#171b25',
          tableColor: '#12151c',
          tableHeaderColor: '#151923',
          inputColor: '#0f1218',
          borderColor: '#232836',
          dividerColor: '#1f2430',
          hoverColor: 'rgba(255,255,255,0.05)',
          textColorBase: '#e6e8ee',
          textColor1: '#e6e8ee',
          textColor2: '#c4c9d6',
          textColor3: '#8b93a7',
        },
        Layout: { color: '#0b0d12', siderColor: '#0e1117', headerColor: 'rgba(11,13,18,0.8)' },
        DataTable: { ...shared.DataTable, tdColor: '#12151c', thColor: '#151923', tdColorHover: '#171b25' },
      }
    : {
        ...shared,
        common: {
          ...shared.common,
          bodyColor: '#f6f7fb',
          cardColor: '#ffffff',
          borderColor: '#e6e8ef',
          dividerColor: '#eceef4',
          textColor1: '#111827',
          textColor2: '#374151',
          textColor3: '#6b7280',
        },
        Layout: { color: '#f6f7fb', siderColor: '#ffffff', headerColor: 'rgba(246,247,251,0.85)' },
      },
)
