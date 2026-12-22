import type { HttpClient } from '@angular/common/http';
import { projectParams } from './api-query';

export type CoveragePackageKind = 'directory' | 'file' | 'component';

/** One breakdown line of a coverage record. `kind` is always set in responses. */
export type CoveragePackage = {
  name: string;
  percent: number;
  kind: CoveragePackageKind;
};

export type CoverageRecord = {
  id: number;
  projectId: number;
  percent: number;
  branch: string;
  commitSha: string;
  note: string;
  packages: CoveragePackage[];
  /** Breakdown line count. On list responses, packages is empty and this signals presence. */
  packageCount: number;
  createdByUserId: number;
  createdByName: string;
  createdAt: string;
};

export type CodeLineRecord = {
  id: number;
  projectId: number;
  productLines: number;
  testLines: number;
  branch: string;
  commitSha: string;
  note: string;
  createdByUserId: number;
  createdByName: string;
  createdAt: string;
};

export type PerfSample = {
  path: string;
  method?: string;
  medianMs: number;
  p95Ms?: number | null;
  ttfbMs?: number | null;
  bytes?: number | null;
  gzipBytes?: number | null;
};

export type PerfRecord = {
  id: number;
  projectId: number;
  label: string;
  note: string | null;
  source: string | null;
  samples: PerfSample[];
  sampleCount: number;
  medianMsAvg: number;
  createdByUserId: number;
  createdByName: string;
  createdAt: string;
};

export function recordApi(http: HttpClient) {
  return {
    getCoverageRecord(id: number, projectId: number) {
      return http.get<CoverageRecord>(`/api/coverage-records/${id}`, {
        params: projectParams(projectId),
      });
    },
    listCoverageRecords(projectId: number) {
      return http.get<{ items: CoverageRecord[] }>('/api/coverage-records', {
        params: projectParams(projectId),
      });
    },
    deleteCoverageRecord(id: number, projectId: number) {
      return http.delete<void>(`/api/coverage-records/${id}`, {
        params: projectParams(projectId),
      });
    },
    listCodeLineRecords(projectId: number) {
      return http.get<{ items: CodeLineRecord[] }>('/api/code-line-records', {
        params: projectParams(projectId),
      });
    },
    deleteCodeLineRecord(id: number, projectId: number) {
      return http.delete<void>(`/api/code-line-records/${id}`, {
        params: projectParams(projectId),
      });
    },
    listPerfRecords(projectId: number) {
      return http.get<{ items: PerfRecord[] }>('/api/perf-records', {
        params: projectParams(projectId),
      });
    },
    getPerfRecord(id: number, projectId: number) {
      return http.get<PerfRecord>(`/api/perf-records/${id}`, {
        params: projectParams(projectId),
      });
    },
    deletePerfRecord(id: number, projectId: number) {
      return http.delete<void>(`/api/perf-records/${id}`, {
        params: projectParams(projectId),
      });
    },
  };
}
