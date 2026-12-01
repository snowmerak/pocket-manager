import { useLayoutEffect, useState, useSyncExternalStore } from "react"

const themeKey = "pocket-manager.theme"
const paletteKey = "pocket-manager.palette"
const systemTheme = window.matchMedia("(prefers-color-scheme: dark)")

export const palettes = [
  { id: "blue", label: "블루" },
  { id: "lavender", label: "라벤더" },
  { id: "mint", label: "민트" },
  { id: "rose", label: "로즈" },
  { id: "apricot", label: "살구" },
]

function readPreference(key) {
  try {
    return window.localStorage.getItem(key)
  } catch {
    return null
  }
}

function writePreference(key, value) {
  try {
    window.localStorage.setItem(key, value)
  } catch {
    // A restricted WebView can still use the current window's preference.
  }
}

function savedTheme() {
  const theme = readPreference(themeKey)
  return theme === "light" || theme === "dark" ? theme : "system"
}

function savedPalette() {
  const id = readPreference(paletteKey)
  return palettes.some((palette) => palette.id === id) ? id : palettes[0].id
}

function subscribeToSystemTheme(listener) {
  systemTheme.addEventListener("change", listener)
  return () => systemTheme.removeEventListener("change", listener)
}

function systemIsDark() {
  return systemTheme.matches
}

export function useTheme() {
  const [theme, setTheme] = useState(savedTheme)
  const [palette, setPalette] = useState(savedPalette)
  const systemDark = useSyncExternalStore(subscribeToSystemTheme, systemIsDark)
  const dark = theme === "system" ? systemDark : theme === "dark"

  useLayoutEffect(() => {
    const root = document.documentElement
    root.classList.toggle("dark", dark)
    root.dataset.palette = palette
  }, [dark, palette])

  function selectTheme(next) {
    setTheme(next)
    writePreference(themeKey, next)
  }

  function selectPalette(next) {
    setPalette(next)
    writePreference(paletteKey, next)
  }

  return { theme, palette, dark, selectTheme, selectPalette }
}
