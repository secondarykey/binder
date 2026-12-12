import {defineConfig} from 'vite'
import react from '@vitejs/plugin-react'
import path from 'path'

const sharedDir = path.resolve(import.meta.dirname, '../../shared/frontend')
// shared/frontend/licenses.js がルートの LICENSE / THIRD_PARTY_LICENSES を ?raw で読む。
// Vite は ?raw 付きの ID も allow と照合するので、ファイル単位では許可できずディレクトリで許可する
// （.env や .git は Vite 既定の deny で引き続き拒否される）。
const repoRoot = path.resolve(import.meta.dirname, '../../..')

/**
 * shared/ ディレクトリ内の bare import（react, @mui 等）を
 * 本プロジェクトの node_modules で解決するプラグイン
 */
function resolveSharedDeps() {
  const anchor = path.resolve(import.meta.dirname, 'src/main.jsx')
  return {
    name: 'resolve-shared-deps',
    async resolveId(source, importer, options) {
      if (!importer || !importer.replace(/\\/g, '/').includes('/shared/')) return null
      if (source.startsWith('.') || source.startsWith('/') || source.startsWith('@shared')) return null
      const resolved = await this.resolve(source, anchor, { ...options, skipSelf: true })
      return resolved
    },
  }
}

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [resolveSharedDeps(), react()],
  resolve: {
    alias: {
      '@shared': sharedDir,
    },
  },
  server: {
    fs: {
      allow: ['.', sharedDir, repoRoot],
    },
  },
  build: {
    rollupOptions: {
      onwarn(warning, warn) {
        if (warning.code === 'MODULE_LEVEL_DIRECTIVE') {
          return;
        }
        warn(warning);
      },
      output: {
        // 土台（React・MUI）を本体と別のチャンクにする。Lite は入口が 1 つで、どれも起動時に要るので
        // 読む量は変わらない（速くも遅くもならない）。1 つのチャンクが 500kB を超える警告を出さないため
        codeSplitting: {
          groups: [
            { name: 'react', test: /node_modules[\\/](react|react-dom|scheduler)[\\/]/ },
            { name: 'mui', test: /node_modules[\\/](@mui|@emotion|@popperjs|react-transition-group|stylis)[\\/]/ },
          ],
        },
      },
    },
  },
})
