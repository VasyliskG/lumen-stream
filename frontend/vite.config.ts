/// <reference types="vitest/config" />
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

// In development the API server runs on :8080 and the storage on :8333. The media
// requests keep their Host header, because it is a part of the signed URL. The short
// form of a proxy rule would replace the header.
export default defineConfig({
  plugins: [react()],
  build: {
    // The first browsers with popover and light-dark(). For older ones light-dark() would
    // turn into variables that ignore the dark parts of a light page, like the player.
    cssTarget: ['chrome123', 'edge123', 'firefox125', 'safari17.5'],
    rolldownOptions: {
      output: {
        // Without this the code that pages share is cut into about twenty small files,
        // and on a slow network every request costs more than the file.
        codeSplitting: { groups: [{ name: 'shared', minShareCount: 2 }] },
      },
    },
  },
  server: {
    proxy: {
      '/api': 'http://localhost:8080',
      '/media': { target: 'http://localhost:8333', changeOrigin: false },
    },
  },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./src/setupTests.ts'],
  },
});
