import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// 编译结果输出到 dist/，由 embed.go 嵌进 bothside 程序。
export default defineConfig({
  plugins: [react()],
  build: {
    outDir: 'dist',
    license: { fileName: 'third-party-licenses.txt' },
    emptyOutDir: true,
  },
})
