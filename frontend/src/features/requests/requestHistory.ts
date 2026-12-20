import type { HelpRequest } from './requestsApi';

export function requestHistorySections(requests: readonly HelpRequest[]) {
  const seen = new Set<number>();
  const sections = new Map<string, { key: string; title: string; data: HelpRequest[] }>();

  for (const request of requests) {
    if (seen.has(request.id)) continue;
    seen.add(request.id);
    const date = new Date(request.created_at);
    const year = date.getFullYear();
    const month = date.getMonth() + 1;
    const key = `${year}-${month}`;
    const section = sections.get(key);
    if (section) section.data.push(request);
    else sections.set(key, { key, title: `Tháng ${month}/${year}`, data: [request] });
  }

  return [...sections.values()];
}
