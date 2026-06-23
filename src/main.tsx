import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./index.css";
import App from "./App";

async function enableMocking() {
  // 注意：vite-plugin-singlefile 会让 import.meta.env.PROD 在 dev 下也为 true，
  // 因此不能用 PROD 判断是否启用 MSW。MSW 仅需 secure context（HTTPS 或 localhost）
  // 即可注册 service worker。生产构建（dist 单文件）里没有 mockServiceWorker.js，
  // SW 注册会自然失败并被 catch，不影响构建产物。
  try {
    const { worker } = await import("./mock/browser");
    // `onUnhandledRequest: 'bypass'` 忽略对未拦截请求的警告
    await worker.start({
      onUnhandledRequest: 'bypass',
      serviceWorker: {
        url: '/mockServiceWorker.js',
        options: { scope: '/' },
      },
    });
    console.log('[MSW] Mocking enabled successfully');
  } catch (error) {
    console.error('[MSW] Failed to enable mocking:', error);
  }
}

enableMocking().then(() => {
  createRoot(document.getElementById("root")!).render(
    <StrictMode>
      <App />
    </StrictMode>
  );
});
