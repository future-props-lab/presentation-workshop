import { runDesktop } from '@fpl/desktop-runtime';
import { fileURLToPath } from 'node:url';
import { resolve } from 'node:path';
const root = fileURLToPath(new URL('../', import.meta.url));
void runDesktop({
  title: '演示工坊', applicationId: 'dsh-presentation-workshop', port: 9362,
  python: resolve(root, '.runtime/venv/bin/python'), cwd: root,
  args: ['-m', 'fpl_presentation.cli', 'desktop'], path: '/apps/presentation-workshop',
  env: {PYTHONPATH: [resolve(root, 'python'), resolve(root, '.runtime/core-source/python')].join(':')},
});
