/**
 * Coverage breakdown limits shared by the upload scripts.
 * Keep in sync with backend/internal/kanban (maxCoveragePackageName, maxCoveragePackageCount)
 * and docs/openapi.yaml (CoveragePackage maxLength, packages maxItems).
 */
export const MAX_NAME_RUNES = 200;
export const MAX_BREAKDOWN_ENTRIES = 500;
