/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        app: 'var(--bg-app)',
        header: 'var(--bg-header)',
        panel: 'var(--bg-panel)',
        card: 'var(--bg-card)',
        field: 'var(--bg-field)',
        chip: 'var(--bg-chip)',
        line: 'var(--border)',
        strong: 'var(--border-strong)',
        ink: 'var(--text-primary)',
        sub: 'var(--text-secondary)',
        muted: 'var(--text-muted)',
        accent: 'var(--accent-bg)',
        'accent-ink': 'var(--accent-fg)',
      },
    },
  },
  plugins: [],
};
