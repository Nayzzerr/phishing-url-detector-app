// Связь страницы с API. Данные выводятся только через textContent —
// разметка из ответа не интерпретируется, поэтому XSS через историю невозможен.

import * as api from "./api.js";
import {
  formatMetric,
  formatPercent,
  formatWhen,
  scoreSentence,
  statsSentence,
  urlFromHash,
  verdictKind,
  verdictLabel,
} from "./format.js";

const $ = (id) => document.getElementById(id);

const ui = {
  form: $("check-form"),
  input: $("url-input"),
  button: $("check-button"),
  error: $("error"),
  result: $("result"),
  verdict: $("verdict"),
  host: $("result-host"),
  fill: $("score-fill"),
  threshold: $("score-threshold"),
  scoreText: $("score-text"),
  reasons: $("reasons"),
  indicators: $("indicators"),
  history: $("history"),
  historyEmpty: $("history-empty"),
  stats: $("stats"),
  modelInfo: $("model-info"),
};

function el(tag, text, className) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  if (className) node.className = className;
  return node;
}

function showError(error) {
  ui.error.replaceChildren(el("strong", error.title ?? "Ошибка"), el("div", error.detail ?? ""));
  ui.error.hidden = false;
}

// Доля от 0 до 1 → ширина/положение в процентах для полосы оценки
const toWidth = (value) => `${Math.min(Math.max(value, 0), 1) * 100}%`;

function renderResult(check) {
  const kind = verdictKind(check.is_phishing);
  ui.verdict.textContent = verdictLabel(check.is_phishing);
  ui.verdict.className = `verdict verdict--${kind}`;
  ui.host.textContent = check.host;
  ui.fill.style.width = toWidth(check.score);
  ui.fill.className = `score__fill score__fill--${kind}`;
  ui.threshold.style.left = toWidth(check.threshold);
  ui.scoreText.textContent = scoreSentence(check.score, check.threshold);
  ui.reasons.replaceChildren(...check.reasons.map((reason) => el("li", reason)));
  ui.indicators.replaceChildren(...check.indicators.map((indicator) => el("li", indicator)));
  ui.result.hidden = false;
}

function renderHistory(items) {
  ui.history.replaceChildren(
    ...items.map((check) => {
      const row = el("tr");
      const kind = verdictKind(check.is_phishing);
      const verdict = el("td");
      verdict.append(el("span", check.is_phishing ? "фишинг" : "норма", `tag tag--${kind}`));
      row.append(
        el("td", check.host, "mono"),
        verdict,
        el("td", formatPercent(check.score), "num"),
        el("td", formatWhen(check.created_at), "muted"),
      );
      return row;
    }),
  );
  ui.historyEmpty.hidden = items.length > 0;
}

function renderModelInfo(info) {
  const facts = [
    ["Версия модели", info.version],
    ["Рабочий порог", formatPercent(info.threshold)],
    ["PR-AUC, тест", formatMetric(info.metrics.test_pr_auc)],
    ["ROC-AUC, тест", formatMetric(info.metrics.test_roc_auc)],
    ["ROC-AUC, новые данные", formatMetric(info.metrics.external_roc_auc)],
  ];
  ui.modelInfo.replaceChildren(
    ...facts.map(([title, value]) => {
      const item = el("div");
      item.append(el("dt", title), el("dd", value));
      return item;
    }),
  );
}

async function refreshHistory() {
  try {
    const [recent, summary] = await Promise.all([api.recentChecks(10), api.stats()]);
    renderHistory(recent.items);
    ui.stats.textContent = statsSentence(summary);
  } catch {
    ui.stats.textContent = "История временно недоступна";
  }
}

async function runCheck(url) {
  ui.error.hidden = true;
  ui.button.disabled = true;
  ui.button.textContent = "Проверяю…";
  try {
    renderResult(await api.checkUrl(url));
    await refreshHistory();
  } catch (error) {
    ui.result.hidden = true;
    showError(error);
  } finally {
    ui.button.disabled = false;
    ui.button.textContent = "Проверить";
  }
}

ui.form.addEventListener("submit", (event) => {
  event.preventDefault();
  const url = ui.input.value.trim();
  if (!url) {
    showError({ title: "Введите адрес", detail: "например, example.com или https://example.com/login" });
    ui.input.focus();
    return;
  }
  runCheck(url);
});

document.querySelectorAll("[data-example]").forEach((button) => {
  button.addEventListener("click", () => {
    ui.input.value = button.dataset.example;
    runCheck(button.dataset.example);
  });
});

refreshHistory();
api.modelInfo().then(renderModelInfo).catch(() => {
  ui.modelInfo.replaceChildren(el("p", "Сведения о модели временно недоступны", "muted small"));
});

// Ссылка вида /#url=example.com сразу запускает проверку
const initialUrl = urlFromHash(location.hash);
if (initialUrl) {
  ui.input.value = initialUrl;
  runCheck(initialUrl);
}
