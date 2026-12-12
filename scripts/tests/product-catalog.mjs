import assert from 'node:assert/strict';

// Keep the public allowlist independent of the directories being tested.
export const products = [
  'artifact-verify',
  'shopify-custom-data-sync',
  'shopify-media-sync',
  'theme-template-sync',
  'web-performance-lab',
];

export function assertProducts(output, installed = false) {
  const count = (label) => new RegExp(label + ' ' + products.length + ' skills\\b');
  assert.match(output, count('Found'));
  if (installed) assert.match(output, count('Installed'));
  for (const name of products) assert.match(output, new RegExp('\\b' + name + '\\b'));
}
