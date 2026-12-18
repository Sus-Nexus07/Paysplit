/**
 * Design tokens extracted from docs-private/figma-key (p-143 to p-146 & web screens).
 */
export const tokens = {
  colors: {
    black: '#000000',
    surfacePage: '#F7F7F7',
    surfaceCard: '#FFFFFF',
    surfaceMuted: '#FBFBFB',
    primary: {
      850: '#0F324A',
      800: '#144362',
      700: '#1F6493',
      600: '#2986C4',
      500: '#33A7F5',
      400: '#5CB9F7',
      300: '#85CAF9',
      200: '#ADDCFB',
      150: '#C2E5FC',
      100: '#D6EDFD',
      50: '#EBF6FE',
    },
    gray: {
      850: '#323232',
      800: '#414141',
      700: '#5F5F5F',
      600: '#7C7C7C',
      500: '#9A9A9A',
      400: '#AEAEAE',
      300: '#C2C2C2',
      200: '#D7D7D7',
      150: '#E1E1E1',
      100: '#EBEBEB',
      50: '#F5F5F5',
    },
    semantic: {
      red: '#FF383C',
      green: '#34C759',
      orange: '#FF9538',
    },
  },
  fontFamily: {
    sans: "'Inter', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif",
    mono: 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace',
  },
  radii: {
    sm: '10px',
    md: '12px',
    lg: '16px',
    full: '9999px',
  },
} as const
