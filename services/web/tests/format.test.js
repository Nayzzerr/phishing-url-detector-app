import assert from "node:assert/strict";
import { test } from "node:test";

import {
  formatMetric,
  formatPercent,
  formatWhen,
  scoreSentence,
  statsSentence,
  urlFromHash,
  verdictKind,
  verdictLabel,
} from "../site/assets/js/format.js";

// Intl для русской локали разделяет число и знак процента неразрывным пробелом
const normalize = (text) => text.replace(/[  ]/g, " ");

test("проценты и метрики в русской записи", () => {
  assert.equal(normalize(formatPercent(0.9843)), "98,4 %");
  assert.equal(formatMetric(0.92184), "0,922");
});

test("вердикт", () => {
  assert.equal(verdictLabel(true), "Похоже на фишинг");
  assert.equal(verdictKind(false), "safe");
});

test("пояснение к оценке учитывает порог", () => {
  assert.match(normalize(scoreSentence(0.9, 0.7)), /не ниже рабочего порога 70 %/);
  assert.match(normalize(scoreSentence(0.1, 0.7)), /ниже рабочего порога/);
});

test("время проверки", () => {
  const now = new Date("2026-10-23T12:00:00Z");
  assert.equal(formatWhen("2026-10-23T11:59:50Z", now), "только что");
  assert.equal(formatWhen("2026-10-23T11:55:00Z", now), "5 минут назад");
  assert.equal(formatWhen("2026-10-23T09:00:00Z", now), "3 часа назад");
  assert.equal(formatWhen("не дата", now), "");
});

test("сводка пустой истории не выводится", () => {
  assert.equal(statsSentence({ total: 0, phishing: 0, last_24h: 0 }), "");
  assert.match(normalize(statsSentence({ total: 1234, phishing: 5, last_24h: 2 })), /Всего 1 234/);
});

test("адрес из фрагмента ссылки", () => {
  assert.equal(urlFromHash("#url=http%3A%2F%2Fexample.com%2Flogin"), "http://example.com/login");
  assert.equal(urlFromHash(""), "");
  assert.equal(urlFromHash("#other=1"), "");
});
