export type DeletionFailure = 'reauthentication' | 'active_requests' | 'session' | 'unknown';

export function deletionFailure(error: unknown): DeletionFailure {
  if (typeof error !== 'object' || error === null || !('status' in error)) return 'unknown';
  const data = 'data' in error ? error.data : undefined;
  const code = typeof data === 'object' && data !== null && 'code' in data ? data.code : undefined;

  if (error.status === 401) return code === 'REAUTHENTICATION_REQUIRED' ? 'reauthentication' : 'session';
  if (error.status === 409 && code === 'ACTIVE_REQUESTS_EXIST') return 'active_requests';
  return 'unknown';
}
