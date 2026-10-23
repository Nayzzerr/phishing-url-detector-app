// Чистые функции форматирования: без DOM и сети, поэтому легко тестируются.

const percent = new Intl.NumberFormat("ru-RU", { style: "percent", maximumFractionDigits: 1 });
const decimal = new Intl.NumberFormat("ru-RU", { minimumFractionDigits: 3, maximumFractionDigits: 3 });
const integer = new Intl.NumberFormat("ru-RU");
const relative = new Intl.RelativeTimeFormat("ru", { numeric: "auto" });
const dateTime = new Intl.DateTimeFormat("ru-RU", { dateStyle: "short", timeStyle: "short" });

/** Доля от 0 до 1 → «98,4 %». */
export function formatPercent(value) {
  return percent.format(value);
}

/** Метрика качества → «0,922». */
export function formatMetric(value) {
  return decimal.format(value);
}

/** Целое число с разделителем разрядов → «1 234». */
export function formatCount(value) {
  return integer.format(value);
}

/** Текст вердикта для пользователя. */
export function verdictLabel(isPhishing) {
  return isPhishing ? "Похоже на фишинг" : "Признаков фишинга нет";
}

/** Модификатор CSS-класса для вердикта. */
export function verdictKind(isPhishing) {
  return isPhishing ? "phishing" : "safe";
}

/** Пояснение к оценке: насколько она выше или ниже порога. */
export function scoreSentence(score, threshold) {
  const relation = score >= threshold ? "не ниже" : "ниже";
  return `Вероятность фишинга — ${formatPercent(score)}, это ${relation} рабочего порога ${formatPercent(threshold)}.`;
}

/** Время проверки: «только что», «5 минут назад», для старых — дата и время. */
export function formatWhen(isoDate, now = new Date()) {
  const date = new Date(isoDate);
  const seconds = Math.round((date.getTime() - now.getTime()) / 1000);
  if (Number.isNaN(seconds)) return "";
  if (Math.abs(seconds) < 45) return "только что";
  const minutes = Math.round(seconds / 60);
  if (Math.abs(minutes) < 60) return relative.format(minutes, "minute");
  const hours = Math.round(minutes / 60);
  if (Math.abs(hours) < 24) return relative.format(hours, "hour");
  return dateTime.format(date);
}

/** Текст сводки по истории проверок. */
export function statsSentence({ total, phishing, last_24h: last24h }) {
  if (!total) return "";
  return `Всего ${formatCount(total)}, из них похожи на фишинг ${formatCount(phishing)} · за сутки ${formatCount(last24h)}`;
}

/** Адрес для проверки из фрагмента ссылки «#url=…» (фрагмент не уходит на сервер). */
export function urlFromHash(hash) {
  const params = new URLSearchParams(hash.replace(/^#/, ""));
  return (params.get("url") ?? "").trim();
}
