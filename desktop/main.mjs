import { runDesktop } from '@fpl/desktop-runtime';
import { fileURLToPath } from 'node:url';
import { resolve } from 'node:path';
import { existsSync } from 'node:fs';
const root = fileURLToPath(new URL('../', import.meta.url));
const brandIcon = resolve(root, '.runtime/assets/brand/presentation-workshop-mark.png');
void runDesktop({
  icon: existsSync(brandIcon) ? brandIcon : resolve(root, 'src/icon.png'),
  title: '演示工坊', applicationId: 'dsh-presentation-workshop', port: 9362,
  python: resolve(root, '.runtime/venv/bin/python'), cwd: root,
  args: ['-m', 'fpl_presentation.cli', 'desktop'], path: '/core/',
  env: {PYTHONPATH: [resolve(root, 'python'), resolve(root, '.runtime/core-source/python')].join(':')},
});
