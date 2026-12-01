import { useCallback, useEffect, useRef, useState } from "react"
import { CircleAlert } from "lucide-react"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { TiinyService } from "../bindings/github.com/snowmerak/pocket-manager"
import { localFormatter, t, translateError } from "./i18n"

export const tiiny = TiinyService

export function isChatModel(model) {
  const type = model.type?.toLowerCase().replace(/[_-]/g, " ") ?? ""
  return !type || /text.*(generation|to text)|llm|chat|vision language/.test(type)
}

export function formatStorageSize(bytes) {
  if (bytes == null) return "—"
  const storageNumber = localFormatter(Intl.NumberFormat, { maximumFractionDigits: 2 })
  for (const [size, unit] of [[1024 ** 3, "GiB"], [1024 ** 2, "MiB"], [1024, "KiB"]]) {
    if (bytes >= size) return `${storageNumber.format(bytes / size)} ${unit}`
  }
  return `${storageNumber.format(bytes)} B`
}

export function fileDataURL(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(reader.result)
    reader.onerror = () => reject(new Error("파일을 읽을 수 없습니다."))
    reader.readAsDataURL(file)
  })
}

export function errorMessage(error) {
  const message = error?.message || (typeof error === "string" ? error : "")
  if (message === "context deadline exceeded") return "Tiiny 응답 시간이 초과됐습니다."
  if (message === "context canceled") return "요청이 취소됐습니다."
  return message || "작업을 완료하지 못했습니다."
}

export function Notice({ children, action }) {
  return (
    <Alert variant="destructive" className="notice">
      <CircleAlert aria-hidden="true" />
      <AlertDescription>
        {translateError(children)}
        {action && <Button variant="link" size="sm" onClick={action}>{t("다시 시도")}</Button>}
      </AlertDescription>
    </Alert>
  )
}

export function Segmented({ label, options, value, onChange, disabled = false }) {
  return (
    <div className="segmented" role="group" aria-label={label}>
      {options.map(([id, text]) => (
        <Button
          key={id}
          type="button"
          size="sm"
          variant={value === id ? "default" : "ghost"}
          aria-pressed={value === id}
          onClick={() => onChange(id)}
          disabled={disabled}
        >
          {t(text)}
        </Button>
      ))}
    </div>
  )
}

export function Meter({ label, value }) {
  return value == null ? (
    <div className="meter meter-unknown" aria-hidden="true" />
  ) : (
    <progress className="meter" aria-label={label} value={value} max={100} />
  )
}

export function useTiinyQuery(request, active, interval = 0) {
  const [result, setResult] = useState({ data: null, error: "", loading: false })
  const generation = useRef(0)
  const refresh = useCallback(async () => {
    const id = ++generation.current
    setResult((current) => ({ ...current, loading: true, error: "" }))
    try {
      const data = await request()
      if (id === generation.current) setResult({ data, error: "", loading: false })
    } catch (error) {
      if (id === generation.current) {
        setResult((current) => ({ ...current, error: errorMessage(error), loading: false }))
      }
    }
  }, [request])

  useEffect(() => {
    if (!active) return
    let timer
    let closed = false
    async function tick() {
      await refresh()
      if (!closed && interval) timer = setTimeout(tick, interval)
    }
    void tick()
    return () => {
      closed = true
      generation.current++
      clearTimeout(timer)
    }
  }, [active, interval, refresh])

  return { ...result, refresh }
}
