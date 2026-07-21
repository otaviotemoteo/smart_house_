/** @type {import('tailwindcss').Config} */
export default {
  // Files scanned for class names — anything not matched here gets purged
  // from the production CSS bundle.
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      // Entrance for device cards: motion carries meaning here — a card sliding
      // in marks a device's first confirmed state arriving over the WebSocket.
      // 200ms sits inside the 150–300ms guideline; pair with motion-safe:.
      keyframes: {
        'card-in': {
          from: { opacity: '0', transform: 'translateY(8px)' },
          to: { opacity: '1', transform: 'translateY(0)' },
        },
      },
      animation: {
        'card-in': 'card-in 200ms ease-out both',
      },
    },
  },
  plugins: [],
};
