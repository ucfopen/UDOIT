import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import test from 'node:test';

const root = fileURLToPath(new URL('../', import.meta.url));

for (const [mode, conflictingEnv, expectedRuntime] of [
  ['production', 'development', 'react/jsx-runtime'],
  ['dev', 'production', 'react/jsx-dev-runtime'],
]) {
  test(`${mode} build selects the matching JSX runtime`, () => {
    execFileSync(process.execPath, ['--input-type=module', '-e', `
      import assert from 'node:assert/strict';
      import Encore from '@symfony/webpack-encore';
      import { transformAsync } from '@babel/core';

      Encore.configureRuntimeEnvironment(${JSON.stringify(mode)});
      const config = (await import('./webpack.config.mjs')).default;
      const rule = config.module.rules.find(rule =>
        rule.use?.some(loader => loader.loader?.includes('babel-loader'))
      );
      const { envName } = rule.use[0].options;
      const result = await transformAsync('const element = <div />', {
        filename: 'assets/js/index.js',
        envName,
      });
      assert.ok(result.code.includes(${JSON.stringify(`from "${expectedRuntime}"`)}));
    `], {
      cwd: root,
      env: { ...process.env, NODE_ENV: conflictingEnv, BABEL_ENV: conflictingEnv },
      stdio: 'pipe',
    });
  });
}
