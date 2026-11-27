/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        carbon: '#111110',
        surface: '#1A1A18',
        surfaceHover: '#242421',
        hairline: '#2A2A27',
        ink: '#F5F5F3',
        muted: '#9E9E98',
        gold: '#C5A46D',
      },
      fontFamily: {
        sans: ['Inter', 'Segoe UI', 'system-ui', '-apple-system', 'sans-serif'],
        mono: ['JetBrains Mono', 'Cascadia Code', 'Consolas', 'monospace'],
      },
      boxShadow: {
        card: '0 4px 16px rgba(0, 0, 0, 0.45)',
        modal: '0 16px 48px rgba(0, 0, 0, 0.72)',
      },
    },
  },
  plugins: [],
};
