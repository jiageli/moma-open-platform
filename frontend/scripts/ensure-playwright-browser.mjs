import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
try {
  const { chromium } = require('playwright');
  const path = chromium.executablePath();
  if (path && fs.existsSync(path)) {
    process.exit(0);
  }
  const result = spawnSync('npx', ['playwright', 'install', 'chromium'], { stdio: 'inherit' });
  if (result.status !== 0) {
    console.warn('[moma] Playwright Chromium 未预装，浏览器门禁运行前请执行 npx playwright install chromium');
  }
} catch (err) {
  console.warn('[moma] 跳过 Playwright 浏览器检查:', err?.message || err);
}
