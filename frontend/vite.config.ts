import { existsSync, readdirSync, rmSync } from 'node:fs'
import path from 'node:path'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig, type Plugin } from 'vite'

const dist = path.resolve(import.meta.dirname, 'dist')

// O Go embute frontend/dist (go:embed) e precisa da pasta mesmo num clone
// novo, antes do primeiro build; por isso dist/.gitkeep fica versionado.
// O Vite normalmente esvazia dist/ inteira; este plugin limpa tudo menos o .gitkeep.
function limparDistMantendoGitkeep(): Plugin {
  return {
    name: 'limpar-dist-mantendo-gitkeep',
    apply: 'build',
    buildStart() {
      if (!existsSync(dist)) return
      for (const nome of readdirSync(dist)) {
        if (nome !== '.gitkeep') rmSync(path.join(dist, nome), { recursive: true, force: true })
      }
    },
  }
}

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss(), limparDistMantendoGitkeep()],
  resolve: {
    alias: {
      '@': path.resolve(import.meta.dirname, './src'),
    },
  },
  build: {
    emptyOutDir: false,
  },
})
