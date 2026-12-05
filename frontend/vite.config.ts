import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

export default defineConfig({
  plugins: [react()],
  // 统一网关下 iframe 地址为 /app/com.ahlson.wireguard.client（无尾斜杠），
  // 相对 base './' 会让浏览器把 ./assets/... 解析成 /app/assets/... 导致 404 黑屏。
  // 必须使用与 gatewayPrefix 一致的绝对路径前缀。
  base: '/app/com.ahlson.wireguard.client/',
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    target: 'es2020',
  },
  server: {
    proxy: {
      '/api': 'http://127.0.0.1:18888',
    },
  },
});
