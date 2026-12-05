import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// 统一网关下 iframe 地址为 /app/fn-wireguard-server（无尾斜杠），
// 必须使用与 gatewayPrefix 一致的绝对路径前缀，否则静态资源 404 黑屏。
export default defineConfig({
  plugins: [react()],
  base: '/app/fn-wireguard-server/',
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    target: 'es2020',
  },
  server: {
    proxy: {
      '/app/fn-wireguard-server/api': 'http://127.0.0.1:18889',
    },
  },
});
