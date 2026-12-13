// Callers supply paths relative to the scanned root, never the host path.
export function isSensitivePath(relativePath) {
  return relativePath.normalize('NFKC').toLowerCase().split(/[/\\]/u).some((name) => {
    if (name.startsWith('.env') && name !== '.env.example') return true;
    if (/^(?:id_(?:rsa|ed25519|ecdsa|dsa)|\.netrc|\.npmrc|\.ssh)$|\.(?:pem|p12|pfx|key)$/.test(name)) {
      return true;
    }
    if (/^\.?(?:cookies?|(?:access[-_]?|refresh[-_]?)?token)\.(?:json|txt)$/.test(name)) return true;
    return /(?:^|[._-])(?:credentials?|secrets?|private[-_]?key)(?:[._-]|$)/.test(name);
  });
}

export function isLocalRunPath(relativePath) {
  return /(?:^|[/\\])\.(?:runtime|codex|superpowers)(?:[/\\]|$)/i.test(relativePath.normalize('NFKC'));
}
