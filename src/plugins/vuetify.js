import '@mdi/font/css/materialdesignicons.css'
import 'vuetify/styles'
import { createVuetify } from 'vuetify'

export default createVuetify({
  theme: {
    defaultTheme: 'vaultDark',
    themes: {
      vaultDark: {
        dark: true,
        colors: {
          background: '#0d1117',
          surface: '#161b22',
          'surface-bright': '#21262d',
          'surface-variant': '#30363d',
          primary: '#38bdf8',
          secondary: '#818cf8',
          accent: '#34d399',
          error: '#f87171',
          warning: '#fbbf24',
          info: '#60a5fa',
          success: '#34d399',
        },
      },
      vaultLight: {
        dark: false,
        colors: {
          background: '#f4f6f9',
          surface: '#ffffff',
          'surface-bright': '#f8fafc',
          'surface-variant': '#e2e8f0',
          primary: '#0284c7',
          secondary: '#4f46e5',
          accent: '#059669',
          error: '#dc2626',
          warning: '#d97706',
          info: '#2563eb',
          success: '#059669',
        },
      },
    },
  },
  defaults: {
    VBtn: {
      rounded: 'lg',
    },
    VCard: {
      rounded: 'xl',
    },
    VTextField: {
      variant: 'outlined',
      density: 'comfortable',
      rounded: 'lg',
    },
    VSelect: {
      variant: 'outlined',
      density: 'comfortable',
      rounded: 'lg',
    },
    VTextarea: {
      variant: 'outlined',
      density: 'comfortable',
      rounded: 'lg',
    },
  },
})
