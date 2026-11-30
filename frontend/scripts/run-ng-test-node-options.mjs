/** Pure helper: merge --localstorage-file into NODE_OPTIONS when missing. */
export function resolveLocalstorageNodeOptions(priorRaw, storePath) {
  const prior = priorRaw?.trim() ?? '';
  const hasLocalstorageFile = /(?:^|\s)--localstorage-file(?:=|\s|$)/.test(prior);
  if (hasLocalstorageFile) {
    return { nodeOptions: prior, needsStoreFile: false };
  }
  const flag = `--localstorage-file=${storePath}`;
  return {
    nodeOptions: [prior, flag].filter(Boolean).join(' '),
    needsStoreFile: true,
  };
}
