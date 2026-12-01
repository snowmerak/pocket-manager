import { useSyncExternalStore } from "react"
import english from "./locales/en.json"
import japanese from "./locales/ja.json"
import koreanModelTypes from "./locales/ko-model-types.json"
import chinese from "./locales/zh-CN.json"

export const languages = [
  ["en", "English"], ["ko", "한국어"], ["ja", "日本語"], ["zh-CN", "简体中文"],
]

const catalogs = { en: english, ko: koreanModelTypes, ja: japanese, "zh-CN": chinese }
const languageKey = "pocket-manager.language"
const subscribers = new Set()
const formatters = new Map()

function savedLanguage() {
  try {
    const value = globalThis.localStorage?.getItem(languageKey)
    if (languages.some(([code]) => code === value)) return value
  } catch {
    // Language changes still work when storage is unavailable.
  }
  return "system"
}

export function resolveLocale(requested) {
  for (const tag of requested) {
    const base = tag.toLowerCase().split("-")[0]
    if (base === "zh") return "zh-CN"
    if (base === "en" || base === "ko" || base === "ja") return base
  }
  return "en"
}

function systemLocale() {
  return resolveLocale(globalThis.navigator?.languages ?? [])
}

const preference = savedLanguage()
let snapshot = { preference, locale: preference === "system" ? systemLocale() : preference }

function updateLanguage(next) {
  const locale = next === "system" ? systemLocale() : next
  if (globalThis.document) document.documentElement.lang = locale
  if (next === snapshot.preference && locale === snapshot.locale) return
  snapshot = { preference: next, locale }
  for (const notify of subscribers) notify()
}

updateLanguage(preference)
globalThis.window?.addEventListener("languagechange", () => updateLanguage(snapshot.preference))

function subscribe(notify) {
  subscribers.add(notify)
  return () => subscribers.delete(notify)
}

export function useLanguage() {
  return useSyncExternalStore(subscribe, () => snapshot)
}

export function setLanguage(next) {
  if (next !== "system" && !languages.some(([code]) => code === next)) return
  try {
    globalThis.localStorage?.setItem(languageKey, next)
  } catch {
    // Keep using the selected language for the current window.
  }
  updateLanguage(next)
}

// The Korean source strings double as message keys and as the Korean catalog.
export function t(source, ...values) {
  if (typeof source !== "string") return source
  const catalog = catalogs[snapshot.locale]
  const message = catalog && Object.hasOwn(catalog, source) ? catalog[source] : source
  return values.length ? message.replace(/\{(\d+)\}/g, (match, index) => values[index] ?? match) : message
}

const formattedErrors = [
  [/^Tiiny가 요청을 처리하지 못했습니다 \(HTTP (\d+)\)\.$/, "Tiiny가 요청을 처리하지 못했습니다 (HTTP {0})."],
  [/^장치 검색 주소를 확인할 수 없습니다\. (.+)$/, "장치 검색 주소를 확인할 수 없습니다. {0}"],
  [/^Tiiny 다운로드를 일시 정지할 수 없습니다\. (.+)$/, "Tiiny 다운로드를 일시 정지할 수 없습니다. {0}"],
  [/^(.+) 재시도 전에 작업 목록을 확인하세요\.$/, "{0} 재시도 전에 작업 목록을 확인하세요."],
]

export function translateError(message) {
  if (typeof message !== "string") return message
  for (const [pattern, key] of formattedErrors) {
    const match = pattern.exec(message)
    if (match) return t(key, translateError(match[1]))
  }
  return t(message)
}

export function localFormatter(Formatter, options) {
  const key = `${snapshot.locale}:${Formatter.name}:${JSON.stringify(options)}`
  if (!formatters.has(key)) formatters.set(key, new Formatter(snapshot.locale, options))
  return formatters.get(key)
}
