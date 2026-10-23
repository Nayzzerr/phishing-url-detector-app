// Клиент REST API. Все ошибки приводятся к ApiError с понятным текстом.

const TIMEOUT_MS = 15000;

export class ApiError extends Error {
  constructor(title, detail = "", status = 0) {
    super(detail ? `${title}: ${detail}` : title);
    this.title = title;
    this.detail = detail;
    this.status = status;
  }
}

async function request(path, options = {}) {
  let response;
  try {
    response = await fetch(path, {
      ...options,
      headers: { Accept: "application/json", ...options.headers },
      signal: AbortSignal.timeout(TIMEOUT_MS),
    });
  } catch (error) {
    const title = error.name === "TimeoutError" ? "Сервис не ответил вовремя" : "Нет связи с сервисом";
    throw new ApiError(title, "проверьте подключение и повторите попытку");
  }
  const body = await response.json().catch(() => null);
  if (!response.ok) {
    // Ошибки API приходят в формате problem+json: title + detail
    throw new ApiError(body?.title ?? `Ошибка ${response.status}`, body?.detail ?? "", response.status);
  }
  return body;
}

export function checkUrl(url) {
  return request("/api/v1/checks", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ url }),
  });
}

export const recentChecks = (limit = 10) => request(`/api/v1/checks?limit=${limit}`);
export const stats = () => request("/api/v1/stats");
export const modelInfo = () => request("/api/v1/model");
