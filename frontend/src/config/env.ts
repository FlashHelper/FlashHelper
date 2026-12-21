export const apiConfigError = 'Đặt EXPO_PUBLIC_API_URL thành URL HTTP(S) kết thúc bằng /api/v1.';

function parseApiBaseUrl(value: string | undefined): string | null {
  if (!value?.trim()) {
    return null;
  }

  try {
    const url = new URL(value.trim());
    if (
      (url.protocol !== 'http:' && url.protocol !== 'https:') ||
      url.username ||
      url.password ||
      url.search ||
      url.hash ||
      !/\/api\/v1\/?$/.test(url.pathname)
    ) {
      return null;
    }

    return url.href.replace(/\/$/, '');
  } catch {
    return null;
  }
}

export const apiBaseUrl = parseApiBaseUrl(process.env.EXPO_PUBLIC_API_URL);
