import assert from 'node:assert/strict';

export const productSkills = [
  'locale-parity',
  'shopify-custom-data-sync',
  'shopify-media-sync',
  'theme-template-sync',
  'web-performance-lab',
];

export function assertProductSkills(output, { installed = false } = {}) {
  const count = productSkills.length;
  assert.match(output, new RegExp(`Found ${count} skills\\b`));
  if (installed) assert.match(output, new RegExp(`Installed ${count} skills\\b`));
  for (const name of productSkills) assert.match(output, new RegExp(`\\b${name}\\b`));
  assert.doesNotMatch(output, /\bopenspec-/);
}
