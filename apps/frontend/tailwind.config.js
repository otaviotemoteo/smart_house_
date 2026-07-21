/** @type {import('tailwindcss').Config} */
export default {
  // Files scanned for class names — anything not matched here gets purged
  // from the production CSS bundle.
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {},
  },
  plugins: [],
};
