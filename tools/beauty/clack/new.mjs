// The questions of a new app and the work after them, as clack's own example has them. It makes nothing.
import { setTimeout as sleep } from 'node:timers/promises';
import * as p from '@clack/prompts';
import color from 'picocolors';

p.intro(color.bgCyan(color.black(' zest new ')));

const answers = await p.group(
  {
    name: () =>
      p.text({
        message: 'Project name',
        placeholder: 'my-app',
        validate: (v) => (v ? undefined : 'It needs a name.'),
      }),
    template: () =>
      p.select({
        message: 'Template',
        options: [
          { value: 'web', label: 'Web app', hint: 'server and pages' },
          { value: 'api', label: 'API', hint: 'JSON over HTTP' },
          { value: 'worker', label: 'Worker', hint: 'jobs from a queue' },
          { value: 'static', label: 'Static site', hint: 'no server' },
        ],
      }),
    features: () =>
      p.multiselect({
        message: 'Features',
        initialValues: ['tests', 'linter'],
        required: false,
        options: [
          { value: 'tests', label: 'Tests', hint: 'on every push' },
          { value: 'linter', label: 'Linter', hint: 'with fixes' },
          { value: 'docker', label: 'Docker image', hint: '42 MB' },
          { value: 'preview', label: 'Preview deploys', hint: 'one a branch' },
        ],
      }),
    sure: () => p.confirm({ message: 'Create it?' }),
  },
  {
    onCancel: () => {
      p.cancel('Nothing was created.');
      process.exit(1);
    },
  },
);
if (!answers.sure) {
  p.outro('Nothing was created.');
  process.exit(0);
}

const files = p.spinner();
files.start('Writing the files');
await sleep(600);
files.stop('Wrote the files');

const packages = p.progress({ max: 40 });
packages.start('Installing packages');
for (let n = 1; n <= 40; n++) {
  await sleep(100);
  packages.advance(1, `Installing packages ${n}/40`);
}
packages.stop('Installed 40 packages');

const git = p.spinner();
git.start('Setting up Git');
await sleep(600);
git.stop('Set up Git');

p.note(`cd ${answers.name}\nzest dev`, 'Next steps');
p.outro(`Created ${answers.name}`);
